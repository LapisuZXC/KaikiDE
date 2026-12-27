#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/../../.." && pwd)"
IMAGE_TAG="${KAIKI_DOCKER_TAG:-kaiki-arch-clean:local}"

docker build -t "$IMAGE_TAG" "$SCRIPT_DIR"
docker run --rm \
    -v "$REPO_ROOT:/src:ro" \
    -v "${KAIKI_DOCKER_PKGCACHE:-kaiki-arch-pkgcache}:/var/cache/pacman/pkg" \
    -e KAIKI_DOCKER_HYPRIMATE="${KAIKI_DOCKER_HYPRIMATE:-0}" \
    -e KAIKI_DOCKER_WINE="${KAIKI_DOCKER_WINE:-0}" \
    "$IMAGE_TAG" /src/tests/docker/arch-clean/verify.sh
