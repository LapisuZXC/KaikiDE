#!/usr/bin/env bash
# Prints the version a build from this checkout carries.
#
#   0.1.0                    exactly the tag v0.1.0, no local edits: a release
#   0.1.0.r5.gbdc695d        5 commits after v0.1.0, at commit bdc695d
#   0.1.0.r5.gbdc695d.dirty  the same, with uncommitted edits to tracked files
#   0.0.0.r21.gbdc695d       no release tag yet
#
# Two builds with different code never share a version, and pacman orders them
# (0.1.0 < 0.1.0.r5... < 0.2.0), the usual scheme for Arch packages built from git.
# Without git (a source tarball) it prints pkgver from packaging/PKGBUILD.
#
#   scripts/version.sh [repo-dir]
set -euo pipefail

root="${1:-$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)}"
pkgver="$(sed -n 's/^pkgver=//p' "$root/packaging/PKGBUILD" 2>/dev/null || true)"

# A checkout owned by another user (the clean-Arch container) is still ours to read.
g() { git -C "$root" -c safe.directory="$root" "$@"; }

if ! g rev-parse --verify -q HEAD >/dev/null 2>&1; then
    if [[ -z "$pkgver" ]]; then
        echo "version: no git history and no pkgver in $root/packaging/PKGBUILD" >&2
        exit 1
    fi
    echo "$pkgver"
    exit 0
fi

hash="$(g rev-parse --short=7 HEAD)"
dirty=""
# A read-only checkout cannot refresh its index; the diff below still works.
g update-index -q --refresh >/dev/null 2>&1 || true
if ! g diff-index --quiet HEAD -- 2>/dev/null; then
    dirty=".dirty"
fi

if desc="$(g describe --tags --long --match 'v[0-9]*' 2>/dev/null)"; then
    # v0.1.0-5-gbdc695d: tag, commits since it, hash.
    rest="${desc%-g*}"
    count="${rest##*-}"
    base="${rest%-*}"
    base="${base#v}"
    base="${base//-/_}" # pkgver may not contain '-'
else
    base="0.0.0"
    count="$(g rev-list --count HEAD)"
fi

if [[ "$count" == 0 && -z "$dirty" && "$base" != 0.0.0 ]]; then
    echo "$base"
else
    echo "${base}.r${count}.g${hash}${dirty}"
fi
