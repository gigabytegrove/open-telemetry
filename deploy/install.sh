#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
ROOT=/root/builds/open-telemetry
SOURCE="$ROOT/source"
DATA="$ROOT/data"
CONTAINER=open-telemetry
ROLLBACK=open-telemetry-rollback
ADDRESS=192.168.0.19
PORT=8796
VERSION="$(cat "$SOURCE/VERSION")"
IMAGE="ghcr.io/gigabytegrove/open-telemetry:$VERSION"
[[ $EUID -eq 0 && $(hostname -s) == dockeradm ]]
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
for cmd in docker curl openssl git; do command -v "$cmd" >/dev/null; done
docker info >/dev/null
mkdir -p "$ROOT"/{artifacts,backups,cache,logs,locks}
exec 9>"$ROOT/locks/deployment.lock"
flock -n 9
if docker inspect "$ROLLBACK" >/dev/null 2>&1; then
  if [[ "$(docker inspect --format '{{.State.Running}}' "$ROLLBACK")" == true ]]; then
    echo "Existing rollback container is running; refusing to modify it." >&2; exit 1
  fi
  ARCHIVE="$ROLLBACK-$(date +%Y%m%d-%H%M%S)"
  docker rename "$ROLLBACK" "$ARCHIVE"
  echo "Previous stopped rollback preserved as $ARCHIVE."
fi
if ! docker pull "$IMAGE"; then
  echo "Registry image unavailable; building the checked-out release source locally."
  docker build --pull -t "$IMAGE" "$SOURCE"
fi
IMAGE_ID="$(docker image inspect --format '{{.Id}}' "$IMAGE")"
install -d -m 0700 -o 10001 -g 10001 "$DATA"
if [[ ! -e "$DATA/admin-password" ]]; then
  openssl rand -hex 32 > "$DATA/admin-password"
  chown 10001:10001 "$DATA/admin-password"
  chmod 0400 "$DATA/admin-password"
fi
if [[ -e "$DATA/telemetry.db" ]]; then
  echo "Backing up existing telemetry database."
  BACKUP="$ROOT/backups/pre-deploy-$(date +%Y%m%d-%H%M%S)"
  install -d -m 0700 -o 10001 -g 10001 "$BACKUP"
  docker run --rm -v "$DATA:/data" -v "$BACKUP:/backup" "$IMAGE_ID" backup /backup/telemetry.db
fi
OLD=0
rollback(){
  trap - ERR
  echo "Deployment failed; restoring previous container." >&2
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  if [[ "$OLD" == 1 ]]; then
    docker rename "$ROLLBACK" "$CONTAINER"
    docker start "$CONTAINER" >/dev/null
  fi
}
if docker inspect "$CONTAINER" >/dev/null 2>&1; then
  docker stop "$CONTAINER"
  docker rename "$CONTAINER" "$ROLLBACK"
  OLD=1
fi
trap 'rollback; exit 1' ERR
docker run -d --name "$CONTAINER" --restart unless-stopped \
  --read-only --cap-drop ALL --security-opt no-new-privileges:true \
  --memory 256m --pids-limit 128 --log-driver none \
  -p "$ADDRESS:$PORT:8796" -v "$DATA:/data" \
  "$IMAGE_ID"
READY=0
for i in $(seq 1 30); do
  if curl -fsS --max-time 2 "http://$ADDRESS:$PORT/healthz" | grep -qx ok; then READY=1; break; fi
  sleep 1
done
[[ "$READY" == 1 ]]
for path in / /privacy /products /faq /protocol /transparency /statistics /site.css /logo.svg /favicon.png; do
  curl -fsS --max-time 10 "http://$ADDRESS:$PORT$path" >/dev/null
  echo "PASS $path"
done
trap - ERR
echo "Open Telemetry $VERSION deployed at https://telemetry.gigabytegrove.net"
echo "Administrator: admin; change password at /admin/password. Initial bootstrap credential: $DATA/admin-password (before first password change)."
echo "Products are disabled on a new database; existing settings are preserved."
if [[ "$OLD" == 1 ]]; then
  echo "Previous container retained, stopped, as $ROLLBACK."
  echo "After verification, remove only that stopped rollback container if desired."
fi
