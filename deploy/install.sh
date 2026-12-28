#!/usr/bin/env bash
set -Eeuo pipefail
umask 077

ROOT="/root/builds/open-telemetry"
SOURCE="$ROOT/source"
DATA="$ROOT/data"
NAME="open-telemetry"
ADDRESS="192.168.0.19"
PORT=8796
STAMP="$(date +%Y%m%d-%H%M%S)-$$"
BACKUP="$ROOT/backups/pre-deploy-$STAMP"
ROLLBACK="$NAME-rollback-$STAMP"

[[ "$EUID" == 0 ]]
[[ "$(hostname -s)" == "dockeradm" ]]

for cmd in docker curl git python3 openssl flock; do
    command -v "$cmd" >/dev/null
done

mkdir -p "$ROOT"/{backups,logs,locks,security}

exec 9>"$ROOT/locks/deployment.lock"
flock -n 9

exec > >(tee -a "$ROOT/logs/deploy-$STAMP.log") 2>&1

cd "$SOURCE"

[[ -z "$(git status --porcelain)" ]]
[[ "$(git branch --show-current)" == main ]]

COMMIT="$(git rev-parse HEAD)"
VERSION="$(cat VERSION)"
QUALIFICATION="$ROOT/security/approved-$COMMIT.json"

[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]

IMAGE="$(python3 - "$QUALIFICATION" "$COMMIT" <<'PY'
import json
import re
import sys

with open(sys.argv[1]) as f:
    q = json.load(f)

assert q["source_commit"] == sys.argv[2]

required = [
    "Go regression tests",
    "Go race detection",
    "Go static analysis",
    "Go source vulnerabilities",
    "Candidate image vulnerabilities",
    "Git history secrets",
    "Current source secrets",
    "Candidate image secrets",
    "Candidate runtime",
    "Backup and rollback",
]

for name in required:
    assert q["checks"].get(name) == "PASS", name

image = q["candidate_image"]
assert re.fullmatch(r"sha256:[0-9a-f]{64}", image)
print(image)
PY
)"

[[ "$(docker image inspect -f '{{.Id}}' "$IMAGE")" == "$IMAGE" ]]

docker tag "$IMAGE" "gigabytegrove/open-telemetry:$VERSION"

[[ ! -L "$DATA" ]]
install -d -m 0700 -o 10001 -g 10001 "$DATA"

if [[ -e "$DATA/telemetry.db" ]]; then
    [[ -f "$DATA/admin-password" ]]
fi

if [[ ! -e "$DATA/admin-password" ]]; then
    openssl rand -hex 32 > "$DATA/admin-password"
    chown 10001:10001 "$DATA/admin-password"
    chmod 0400 "$DATA/admin-password"
fi

[[ -f "$DATA/admin-password" ]]
[[ ! -L "$DATA/admin-password" ]]

OLD=""
STOPPED=0
RENAMED=0
CREATED=0
SNAPSHOT=0

if docker container inspect "$NAME" >/dev/null 2>&1; then
    OLD="$(docker inspect -f '{{.Id}}' "$NAME")"
    [[ "$(docker inspect -f '{{.State.Health.Status}}' "$OLD")" == healthy ]]
fi

wait_healthy() {
    local container="$1"

    for attempt in $(seq 1 60); do
        if [[ "$(docker inspect -f '{{.State.Health.Status}}' "$container" 2>/dev/null)" == healthy ]]; then
            return 0
        fi

        [[ "$(docker inspect -f '{{.State.Running}}' "$container" 2>/dev/null)" == true ]] || return 1

        sleep 2
    done

    return 1
}

recover() {
    local rc="$1"

    trap - EXIT INT TERM
    set +e

    [[ "$rc" != 0 ]] || return 0

    echo "Deployment failed; recovering previous state." >&2

    if [[ "$CREATED" == 1 ]]; then
        docker rm -f "$NAME" || exit 1
    fi

    if [[ "$CREATED" == 1 && "$SNAPSHOT" == 1 ]]; then
        FAILED="$ROOT/data-failed-$STAMP"

        mv "$DATA" "$FAILED" || exit 1

        if ! cp -a "$BACKUP/data" "$DATA"; then
            echo "CRITICAL: Restore failed. Backup: $BACKUP" >&2
            exit 1
        fi

        echo "PASS: Pre-deployment data restored."
        echo "Failed candidate data: $FAILED"
    fi

    if [[ -n "$OLD" && "$STOPPED" == 1 ]]; then
        if [[ "$RENAMED" == 1 ]]; then
            docker rename "$OLD" "$NAME" || exit 1
        fi

        docker start "$OLD" || exit 1

        if ! wait_healthy "$OLD"; then
            echo "CRITICAL: Previous container failed recovery." >&2
            exit 1
        fi

        echo "PASS: Previous container recovered."
    fi

    exit "$rc"
}

trap 'recover $?' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [[ -n "$OLD" ]]; then
    STOPPED=1
    docker stop --time 30 "$OLD"
fi

echo "=== Create consistent data snapshot ==="

install -d -m 0700 "$BACKUP"
cp -a "$DATA" "$BACKUP/data"

if [[ -f "$BACKUP/data/telemetry.db" ]]; then
    python3 - "$BACKUP/data/telemetry.db" <<'PY'
from pathlib import Path
import sqlite3
import sys

uri = Path(sys.argv[1]).resolve().as_uri() + "?mode=ro"

with sqlite3.connect(uri, uri=True, timeout=10) as db:
    assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
    assert not db.execute("PRAGMA foreign_key_check").fetchall()

print("PASS: Backup database integrity.")
PY
fi

SNAPSHOT=1

if [[ -n "$OLD" ]]; then
    docker rename "$OLD" "$ROLLBACK"
    RENAMED=1
fi

echo "=== Start qualified local image ==="

docker create \
    --name "$NAME" \
    --restart unless-stopped \
    --user 10001:10001 \
    --read-only \
    --cap-drop ALL \
    --security-opt no-new-privileges:true \
    --memory 256m \
    --memory-swap 256m \
    --cpus 1.0 \
    --pids-limit 128 \
    --ulimit nofile=4096:4096 \
    --tmpfs /tmp:rw,noexec,nosuid,nodev,size=64m,mode=1777 \
    --env SQLITE_TMPDIR=/tmp \
    --log-driver none \
    --publish "$ADDRESS:$PORT:8796" \
    --mount "type=bind,src=$DATA,dst=/data" \
    "$IMAGE"

CREATED=1

docker start "$NAME"
wait_healthy "$NAME"

URL="http://$ADDRESS:$PORT"

curl -fsS --max-time 5 "$URL/healthz" | grep -qx ok

for path in \
    / /privacy /products /faq /protocol \
    /transparency /statistics /site.css \
    /workspace.js /logo.svg /favicon.png \
    /admin/login
do
    CODE="$(curl -sS --max-time 10 \
        -o /dev/null -w '%{http_code}' "$URL$path")"

    [[ "$CODE" == 200 ]]
    echo "PASS: $path"
done

for path in \
    /admin /admin/products /admin/products/register \
    /admin/statistics /admin/devices /admin/security \
    /admin/repositories /admin/password
do
    CODE="$(curl -sS --max-time 10 \
        -o /dev/null -w '%{http_code}' "$URL$path")"

    [[ "$CODE" == 303 ]]
    echo "PASS: Protected $path"
done

curl -fsS --max-time 15 \
    https://telemetry.gigabytegrove.net/healthz |
    grep -qx ok

docker inspect "$NAME" | python3 -c '
import json
import sys

c = json.load(sys.stdin)[0]
h = c["HostConfig"]

assert c["Config"]["User"] == "10001:10001"
assert h["ReadonlyRootfs"]
assert not h["Privileged"]
assert "ALL" in h["CapDrop"]
assert "no-new-privileges:true" in h["SecurityOpt"]
assert h["Memory"] == 268435456
assert h["MemorySwap"] == 268435456
assert h["NanoCpus"] == 1000000000
assert h["PidsLimit"] == 128
assert h["LogConfig"]["Type"] == "none"
assert not h.get("Devices")
assert "/tmp" in h["Tmpfs"]

mounts = c["Mounts"]

assert len(mounts) == 1
assert mounts[0]["Destination"] == "/data"
assert mounts[0]["RW"]

print("PASS: Runtime restrictions.")
'

trap - EXIT INT TERM

echo "Open Telemetry $VERSION deployed."
echo "Source: $COMMIT"
echo "Image: $IMAGE"
echo "Backup: $BACKUP"
echo "Portal: https://telemetry.gigabytegrove.net"

if [[ -n "$OLD" ]]; then
    echo "Previous container retained: $ROLLBACK"
fi
