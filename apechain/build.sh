#!/usr/bin/env bash
# Build the ApeChain nitro image (linux/amd64) from the checked-out commit.
#
#   apechain/build.sh <version> [prior-machines-dir]
#
# <version>      e.g. v3.9.9. Image is tagged nitro-node:apechain-<version>-<short sha>.
# [prior-machines-dir]  directory of <module-root>/ machines (v2 format) to carry into the image.
set -euo pipefail

: "${EXPECTED_ROOT:=0x2d3acbadc839b74d7a12f88f4d9246b61211cd97e314887a48f43635b7831473}"
: "${APECHAIN_MARKER:=underflow detected in fixed}"
: "${FIX_MARKER:=SelfDestruct Debt journal fix}"
PLATFORM=linux/amd64
MACHINE=/home/user/target/machines/latest

VERSION=${1:?version required, e.g. v3.9.9}
PRIOR_MACHINES=${2:-}

cd "$(git rev-parse --show-toplevel)"

[ -z "$(git status --porcelain --ignore-submodules=none)" ] || { echo "working tree or submodules not clean"; git status --short; exit 1; }
find . -name '._*' -print -quit | grep -q . && { echo "macOS ._ files present"; exit 1; }

REV=$(git rev-parse HEAD)
IMAGE="nitro-node:apechain-${VERSION}-${REV:0:7}"
# The image gets its final tag only after every check passes.
CANDIDATE="${IMAGE}-unchecked"

# .git is not in the build context, so stamp nitro --version explicitly.
# A non-semver tag stays out of upstream's release-version bounds checks.
docker buildx build --platform "$PLATFORM" --load --target nitro-node -t "$CANDIDATE" \
  --build-arg tag="apechain-${VERSION}" \
  --build-arg commit="${REV:0:7}" \
  --build-arg datetime="$(git log -1 --format=%cI HEAD)" \
  --build-arg modified=false \
  --label org.opencontainers.image.revision="$REV" \
  --label org.opencontainers.image.source="$(git remote get-url origin)" .

ROOT=$(docker run --rm --platform "$PLATFORM" --entrypoint cat "$CANDIDATE" "$MACHINE/module-root.txt")
[ "$ROOT" = "$EXPECTED_ROOT" ] || { echo "module root $ROOT != expected $EXPECTED_ROOT"; exit 1; }
for marker in "$APECHAIN_MARKER" "$FIX_MARKER"; do
  docker run --rm --platform "$PLATFORM" --entrypoint grep "$CANDIDATE" -aqF -- "$marker" "$MACHINE/replay.wasm" \
    || { echo "replay.wasm does not contain \"$marker\""; exit 1; }
done

if [ -n "$PRIOR_MACHINES" ]; then
  docker buildx build --platform "$PLATFORM" --load -f apechain/Dockerfile.validator -t "$CANDIDATE" \
    --build-arg BASE_IMAGE="$CANDIDATE" --build-context prior="$PRIOR_MACHINES" \
    --label org.opencontainers.image.revision="$REV" apechain
fi

docker tag "$CANDIDATE" "$IMAGE"
docker rmi "$CANDIDATE" > /dev/null

echo "built $IMAGE"
echo "  revision    $REV"
echo "  module root $ROOT"
docker run --rm --platform "$PLATFORM" --entrypoint ls "$IMAGE" /home/user/target/machines
