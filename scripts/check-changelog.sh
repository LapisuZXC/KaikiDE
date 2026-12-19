#!/usr/bin/env bash
# Checks that CHANGELOG.md is in step with packaging/PKGBUILD:
#
#   - the top section is "## Unreleased" (work in progress) or "## <pkgver>"
#     (a release being cut); anything else means pkgver was bumped without
#     renaming the section, or the other way round;
#   - there is at most one "## Unreleased";
#   - with --release (the release workflow): the top section must be
#     "## <pkgver>" and must not be empty, since it becomes the release notes.
#
#   scripts/check-changelog.sh [repo-dir] [--release]
set -euo pipefail

root="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
release=0
for arg in "$@"; do
    case "$arg" in
        --release) release=1 ;;
        *) root="$arg" ;;
    esac
done

changelog="$root/CHANGELOG.md"
pkgver="$(sed -n 's/^pkgver=//p' "$root/packaging/PKGBUILD")"
fail() { echo "check-changelog: $*" >&2; exit 1; }

[[ -f "$changelog" ]] || fail "no CHANGELOG.md"
[[ -n "$pkgver" ]] || fail "no pkgver in packaging/PKGBUILD"

top="$(sed -n 's/^## //p' "$changelog" | head -n1)"
unreleased="$(grep -c '^## Unreleased$' "$changelog" || true)"
[[ "$unreleased" -le 1 ]] || fail "more than one '## Unreleased' section"

if [[ "$release" -eq 1 ]]; then
    [[ "$top" == "$pkgver" ]] || fail "release $pkgver: the top section is '## $top', want '## $pkgver'"
    notes="$(awk '/^## /{n++} n==1 && !/^## /' "$changelog" | grep -c '[^[:space:]]' || true)"
    [[ "$notes" -gt 0 ]] || fail "release $pkgver: the '## $pkgver' section is empty"
    exit 0
fi

case "$top" in
    Unreleased | "$pkgver") ;;
    *) fail "the top section is '## $top'; want '## Unreleased' or '## $pkgver' (pkgver in packaging/PKGBUILD)" ;;
esac
