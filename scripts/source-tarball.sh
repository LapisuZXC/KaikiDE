#!/usr/bin/env bash
# Writes KaikiDE-<pkgver>.tar.gz, the source tarball packaging/PKGBUILD builds from
# ($KAIKI_PKGVER, when set, replaces pkgver in the name).
#
# The release workflow runs it on a clean tag checkout to produce the release asset;
# install.sh and the clean-Arch test run it on the working tree, so a local build
# includes uncommitted changes. Files git ignores are left out either way.
# The archive is reproducible: fixed order, owner and mtime (SOURCE_DATE_EPOCH,
# else the last commit time), and gzip without a timestamp.
set -euo pipefail

if [[ $# -ne 1 ]]; then
    echo "usage: $0 <output-dir>" >&2
    exit 2
fi
# Resolve the output dir against the caller's directory before changing into the repo.
mkdir -p "$1"
out_dir="$(cd -- "$1" && pwd)"
REPO_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$REPO_ROOT"

# A checkout owned by another user (the clean-Arch container) is still ours to read.
git_ro() { git -c safe.directory="$REPO_ROOT" "$@"; }

# KAIKI_PKGVER names a build from a checkout (scripts/version.sh); a release
# uses pkgver from packaging/PKGBUILD.
pkgver="${KAIKI_PKGVER:-$(sed -n 's/^pkgver=//p' packaging/PKGBUILD)}"
if [[ -z "$pkgver" ]]; then
    echo "source-tarball: no pkgver in packaging/PKGBUILD" >&2
    exit 1
fi
name="KaikiDE-${pkgver}"
epoch="${SOURCE_DATE_EPOCH:-$(git_ro log -1 --format=%ct)}"

out="${out_dir}/${name}.tar.gz"
list="$(mktemp)"
trap 'rm -f "$list"' EXIT

# Tracked and untracked-but-not-ignored files; tracked files deleted in the
# working tree are skipped rather than failing tar.
while IFS= read -r -d '' f; do
    [[ -e "$f" || -L "$f" ]] && printf '%s\0' "$f"
done < <(git_ro ls-files -z --cached --others --exclude-standard) | sort -zu >"$list"

tar --create --null --files-from="$list" \
    --sort=name --mtime="@${epoch}" --owner=0 --group=0 --numeric-owner \
    --transform="s,^,${name}/,S" \
    | gzip -n -9 >"$out"
echo "$out"
