#!/usr/bin/env bash
# Tests for the release helper scripts (version.sh, check-changelog.sh): each
# case builds a throwaway git repo, so nothing here touches this checkout. At
# the end, read-only checks that the shell shaders were rebuilt and that the
# bundled sound theme matches its manifest.
set -euo pipefail

SCRIPTS="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

expect() { # name, want, got
    if [[ "$2" == "$3" ]]; then
        echo "ok   $1"
    else
        echo "FAIL $1: want '$2', got '$3'"
        fails=$((fails + 1))
    fi
}

expect_match() { # name, regex, got
    if [[ "$3" =~ $2 ]]; then
        echo "ok   $1"
    else
        echo "FAIL $1: '$3' does not match /$2/"
        fails=$((fails + 1))
    fi
}

new_repo() { # dir pkgver
    mkdir -p "$1/packaging"
    printf 'pkgname=kaiki-de\npkgver=%s\npkgrel=1\n' "$2" >"$1/packaging/PKGBUILD"
    git -C "$1" init -q
    git -C "$1" -c user.name=t -c user.email=t@example.invalid add -A
    git -C "$1" -c user.name=t -c user.email=t@example.invalid commit -qm init
}

commit() { # dir file
    echo "$RANDOM" >>"$1/$2"
    git -C "$1" add -A
    git -C "$1" -c user.name=t -c user.email=t@example.invalid commit -qm "change $2"
}

# --- version.sh ---
r="$tmp/v"
new_repo "$r" 0.1.0
commit "$r" a
expect_match "no tag yet: 0.0.0 plus the commit count" '^0\.0\.0\.r2\.g[0-9a-f]{7}$' "$("$SCRIPTS/version.sh" "$r")"

git -C "$r" tag v0.1.0
expect "on a clean tag: the release version" "0.1.0" "$("$SCRIPTS/version.sh" "$r")"

echo edit >>"$r/a"
expect_match "a dirty tree is marked" '^0\.1\.0\.r0\.g[0-9a-f]{7}\.dirty$' "$("$SCRIPTS/version.sh" "$r")"
git -C "$r" checkout -q -- a

commit "$r" b
commit "$r" c
hash="$(git -C "$r" rev-parse --short=7 HEAD)"
expect "two commits after the tag" "0.1.0.r2.g${hash}" "$("$SCRIPTS/version.sh" "$r")"

# pacman must order these: release < later commits < next release.
v1="$("$SCRIPTS/version.sh" "$r")"
if command -v vercmp >/dev/null; then
    expect "vercmp 0.1.0 < $v1" "-1" "$(vercmp 0.1.0 "$v1")"
    expect "vercmp $v1 < 0.2.0" "-1" "$(vercmp "$v1" 0.2.0)"
fi

n="$tmp/nogit"
mkdir -p "$n/packaging"
printf 'pkgver=0.3.0\n' >"$n/packaging/PKGBUILD"
expect "without git: pkgver" "0.3.0" "$("$SCRIPTS/version.sh" "$n")"

# --- check-changelog.sh ---
c="$tmp/c"
mkdir -p "$c/packaging"
printf 'pkgver=0.2.0\n' >"$c/packaging/PKGBUILD"
cl() { printf '# Changelog\n\n%s\n' "$1" >"$c/CHANGELOG.md"; "$SCRIPTS/check-changelog.sh" "$c" "${@:2}" >/dev/null 2>&1 && echo pass || echo fail; }

expect "Unreleased on top passes" pass "$(cl $'## Unreleased\n- x\n\n## 0.1.0\n- y')"
expect "the pkgver section on top passes" pass "$(cl $'## 0.2.0\n- x\n\n## 0.1.0\n- y')"
expect "an old version on top fails (pkgver bumped, section not renamed)" fail "$(cl $'## 0.1.0\n- y')"
expect "two Unreleased sections fail" fail "$(cl $'## Unreleased\n- x\n\n## Unreleased\n- z')"
expect "--release needs the pkgver section on top" fail "$(cl $'## Unreleased\n- x\n\n## 0.1.0\n- y' --release)"
expect "--release with the pkgver section passes" pass "$(cl $'## 0.2.0\n- x' --release)"
expect "--release with an empty section fails" fail "$(cl $'## 0.2.0\n\n## 0.1.0\n- y' --release)"

# --- update.sh ---
# An upstream repo and a clone of it, each holding the scripts under test; the
# clone's install.sh and kaiki are stubs that record how they were called.
up="$tmp/up"
mkdir -p "$up/scripts" "$up/packaging"
cp "$SCRIPTS/update.sh" "$SCRIPTS/version.sh" "$up/scripts/"
printf '#!/usr/bin/env bash\necho "install $*" >>"$UPDATE_LOG"\n' >"$up/scripts/install.sh"
chmod +x "$up/scripts/install.sh"
printf 'pkgver=0.1.0\n' >"$up/packaging/PKGBUILD"
git -C "$up" init -q -b main
git -C "$up" add -A
git -C "$up" -c user.name=t -c user.email=t@example.invalid commit -qm init
git -C "$up" tag v0.1.0
git clone -q "$up" "$tmp/co"
co="$tmp/co"
stubs="$tmp/stubs"
mkdir -p "$stubs"
printf '#!/usr/bin/env bash\necho "kaiki $*" >>"$UPDATE_LOG"\n' >"$stubs/kaiki"
chmod +x "$stubs/kaiki"
export UPDATE_LOG="$tmp/update.log"
upd() { PATH="$stubs:$PATH" "$co/scripts/update.sh" "$@" 2>&1; }

expect_match "up to date" 'is up to date' "$(upd)"
expect "--check when up to date exits 0" 0 "$(upd --check >/dev/null; echo $?)"

commit "$up" feature
expect "--check with a new commit exits 10" 10 "$(upd --check >/dev/null; echo $?)"
before="$(git -C "$co" rev-parse HEAD)"
expect_match "--dry-run lists the new commit" 'change feature' "$(upd --dry-run)"
expect "--dry-run leaves HEAD" "$before" "$(git -C "$co" rev-parse HEAD)"
expect "--dry-run runs nothing" "" "$(cat "$UPDATE_LOG" 2>/dev/null)"

echo edit >>"$co/scripts/version.sh"
expect "uncommitted changes refuse" 1 "$(upd --yes >/dev/null; echo $?)"
git -C "$co" checkout -q -- scripts/version.sh

out="$(upd --yes)"
expect "--yes pulls" "$(git -C "$up" rev-parse HEAD)" "$(git -C "$co" rev-parse HEAD)"
expect "install.sh keeps install-time choices" "install --skip-shell --skip-autostart --skip-hyprimate --yes" "$(sed -n 1p "$UPDATE_LOG")"
expect "the active theme is regenerated" "kaiki theme switch" "$(sed -n 2p "$UPDATE_LOG")"
expect_match "reports the new version" 'updated: 0\.1\.0 -> 0\.1\.0\.r1\.g' "$out"

commit "$co" local
expect "local commits refuse" 1 "$(upd --yes >/dev/null; echo $?)"

# The compiled shaders must be rebuilt with their sources: make shaders
# records each source's hash in sources.sha256 when it compiles them. A hash
# rather than recompiling, so the check needs no qsb (CI has none) and does
# not depend on the qsb version.
expect "shell shaders were rebuilt after a change (make shaders)" ok \
    "$(cd "$SCRIPTS/../shell/shaders" && sha256sum --check --quiet --strict sources.sha256 >/dev/null 2>&1 && echo ok || echo stale)"
expect "every shader source is in sources.sha256" \
    "$(cd "$SCRIPTS/../shell/shaders" && ls ./*.frag | sed 's|^\./||' | sort | tr '\n' ' ')" \
    "$(awk '{print $2}' "$SCRIPTS/../shell/shaders/sources.sha256" | sort | tr '\n' ' ')"

# The bundled sound theme is rendered by `make sounds`, which records every
# file's hash. A file edited by hand, a stale one or one the manifest does
# not list fails here; that the files are what the generator renders now is
# a Go test (tools/soundgen/shrine).
for theme in "$SCRIPTS"/../configs/sounds/*/; do
    name="$(basename "$theme")"
    expect "sound theme $name matches its manifest (make sounds)" ok \
        "$(cd "$theme" && sha256sum --check --quiet --strict sources.sha256 >/dev/null 2>&1 && echo ok || echo stale)"
    expect "every file of sound theme $name is in sources.sha256" \
        "$(cd "$theme" && find . -type f ! -name sources.sha256 | sed 's|^\./||' | sort | tr '\n' ' ')" \
        "$(awk '{print $2}' "$theme/sources.sha256" | sort | tr '\n' ' ')"
done

if [[ "$fails" -gt 0 ]]; then
    echo "scripts: $fails failure(s)"
    exit 1
fi
echo "scripts: OK"
