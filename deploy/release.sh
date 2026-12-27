#!/usr/bin/env bash
set -Eeuo pipefail
umask 077
trap 'echo "ERROR: Release failed at line $LINENO" >&2' ERR
ROOT=/root/builds/open-telemetry
SOURCE="$ROOT/source"
REPO=gigabytegrove/open-telemetry
REGISTRY="ghcr.io/$REPO"
BUILDER=open-telemetry-builder
[[ "$EUID" == 0 && "$(hostname -s)" == dockeradm ]] || { echo "Run as root on dockeradm." >&2; exit 1; }
for cmd in docker git gh flock sha256sum; do command -v "$cmd" >/dev/null; done
docker info >/dev/null
docker buildx version
gh auth status --hostname github.com
[[ "$(git -C "$SOURCE" branch --show-current)" == main ]]
[[ -z "$(git -C "$SOURCE" status --porcelain)" ]] || { echo "Source has uncommitted changes." >&2; exit 1; }
git -C "$SOURCE" fetch origin main
COMMIT="$(git -C "$SOURCE" rev-parse HEAD)"
[[ "$COMMIT" == "$(git -C "$SOURCE" rev-parse origin/main)" ]] || { echo "Source must match origin/main." >&2; exit 1; }
VERSION="$(tr -d '\r\n' < "$SOURCE/VERSION")"
[[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
grep -Fx "const version = \"$VERSION\"" "$SOURCE/main.go"
IMAGE="$REGISTRY:$VERSION"
ARTIFACTS="$ROOT/artifacts/$VERSION"
mkdir -p "$ROOT"/{artifacts,backups,cache,logs,locks} "$ARTIFACTS" "$ROOT/cache/go-mod" "$ROOT/cache/go-build"
exec 9>"$ROOT/locks/release.lock"
flock -n 9
if gh release view "v$VERSION" --repo "$REPO" >/dev/null 2>&1; then
  echo "Release v$VERSION already exists; refusing to overwrite it." >&2
  exit 1
fi
echo "=== Local qualification and binary build ($COMMIT) ==="
docker run --rm \
  --mount "type=bind,src=$SOURCE,dst=/src,readonly" \
  --mount "type=bind,src=$ARTIFACTS,dst=/out" \
  --mount "type=bind,src=$ROOT/cache/go-mod,dst=/go/pkg/mod" \
  --mount "type=bind,src=$ROOT/cache/go-build,dst=/root/.cache/go-build" \
  -w /src golang:1.26.12-alpine sh -ec '
    go mod download
    CGO_ENABLED=0 go test -buildvcs=false ./...
    CGO_ENABLED=0 go vet ./...
    for arch in amd64 arm64; do
      CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags="-s -w" -o "/out/open-telemetry-linux-$arch" .
    done
  '
(
  cd "$ARTIFACTS"
  sha256sum open-telemetry-linux-amd64 open-telemetry-linux-arm64 > SHA256SUMS
  sha256sum -c SHA256SUMS
)
echo "=== Local multi-architecture image build and GHCR publish ==="
if ! docker buildx inspect "$BUILDER" >/dev/null 2>&1; then
  docker buildx create --name "$BUILDER" --driver docker-container >/dev/null
fi
docker buildx build --builder "$BUILDER" \
  --platform linux/amd64,linux/arm64 --push \
  --label "org.opencontainers.image.source=https://github.com/$REPO" \
  --label "org.opencontainers.image.revision=$COMMIT" \
  --label "org.opencontainers.image.version=$VERSION" \
  --tag "$IMAGE" --tag "$REGISTRY:latest" \
  --metadata-file "$ARTIFACTS/image-metadata.json" "$SOURCE"
docker buildx imagetools inspect "$IMAGE"
echo "=== GitHub release publication ==="
gh release create "v$VERSION" \
  "$ARTIFACTS/open-telemetry-linux-amd64" \
  "$ARTIFACTS/open-telemetry-linux-arm64" \
  "$ARTIFACTS/SHA256SUMS" \
  "$ARTIFACTS/image-metadata.json" \
  --repo "$REPO" --target "$COMMIT" \
  --title "Open Telemetry $VERSION" --notes-file "$SOURCE/CHANGELOG.md"
gh release view "v$VERSION" --repo "$REPO" --json url,tagName
echo "Release artifacts: $ARTIFACTS"
