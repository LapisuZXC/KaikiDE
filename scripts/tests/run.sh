#!/usr/bin/env bash
# Tests for the helper scripts (version.sh, check-changelog.sh, update.sh, repair.sh,
# smoke.sh and the package lists of install.sh): each case builds a throwaway git repo or
# HOME, so nothing here touches this checkout or the real home. At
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
printf '#!/usr/bin/env bash\necho "install $*" >>"$UPDATE_LOG"\n[[ ! -e "$(dirname "$UPDATE_LOG")/install-fails" ]]\n' >"$up/scripts/install.sh"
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
# The installed package is what $tmp/installed says; no file, no package. The
# install.sh stub of the clone fails while $tmp/install-fails exists.
printf '#!/usr/bin/env bash\n[[ "$*" == "-Q kaiki-de" && -f "%s" ]] && echo "kaiki-de $(cat "%s")-1"\n' "$tmp/installed" "$tmp/installed" >"$stubs/pacman"
printf '#!/usr/bin/env bash\nif [[ "$1" == "$2" ]]; then echo 0; elif [[ "$(printf "%%s\\n" "$@" | sort -V | head -n 1)" == "$1" ]]; then echo -1; else echo 1; fi\n' >"$stubs/vercmp"
chmod +x "$stubs/pacman" "$stubs/vercmp"
export UPDATE_LOG="$tmp/update.log"
upd() { XDG_STATE_HOME="$tmp/upd-state" PATH="$stubs:$PATH" "$co/scripts/update.sh" "$@" 2>&1; }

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
expect "install.sh keeps install-time choices" "install --skip-shell --skip-autostart --skip-login --skip-hyprimate --skip-wine --skip-user-packages --yes" "$(sed -n 1p "$UPDATE_LOG")"
expect "the active theme is regenerated" "kaiki theme switch" "$(sed -n 2p "$UPDATE_LOG")"
expect_match "reports the new version" 'updated: 0\.1\.0 -> 0\.1\.0\.r1\.g' "$out"

# A run that stopped after the pull (a failed build, a declined question) is
# picked up by the next one, although the checkout has nothing new.
new="$("$co/scripts/version.sh" "$co")"
printf '0.1.0' >"$tmp/installed"
expect "an older installed package: --check exits 10" 10 "$(upd --check >/dev/null; echo $?)"
expect_match "an older installed package is named" "$new is pulled.*installed package: 0\.1\.0\)" "$(upd --check)"
: >"$UPDATE_LOG"
expect_match "an older installed package: --dry-run plans the install" 'install\.sh --skip-shell' "$(upd --dry-run)"
expect "an older installed package: --dry-run runs nothing" "" "$(cat "$UPDATE_LOG")"
out="$(upd --yes)"
expect_match "an older installed package is reinstalled" '^install --skip-shell' "$(cat "$UPDATE_LOG")"
expect_match "and the versions are reported" "updated: 0\.1\.0 -> $new" "$out"
printf '%s' "$new" >"$tmp/installed"
expect_match "the current package is up to date" 'is up to date' "$(upd)"
printf '9.0.0' >"$tmp/installed"
expect "a newer installed package is left alone" 0 "$(upd --check >/dev/null; echo $?)"
rm "$tmp/installed"
expect "no package installed (make install): the checkout decides" 0 "$(upd --check >/dev/null; echo $?)"

commit "$up" more
touch "$tmp/install-fails"
expect "a failed install fails the update" 1 "$(upd --yes >/dev/null; echo $?)"
# The build can be done and the deploy declined: the package is then current.
"$co/scripts/version.sh" "$co" | tr -d '\n' >"$tmp/installed"
expect "after a failed install --check exits 10" 10 "$(upd --check >/dev/null; echo $?)"
expect "a failed install fails again until it works" 1 "$(upd --yes >/dev/null; echo $?)"
rm "$tmp/install-fails"
expect_match "the next run finishes the install" 'KaikiDE updated' "$(upd --yes)"
expect_match "then it is up to date" 'is up to date' "$(upd)"

# install.sh leaves the mark when it was told not to import theme repositories.
mkdir -p "$tmp/upd-state/kaiki"
touch "$tmp/upd-state/kaiki/skip-theme-repos"
expect_match "declined theme repositories stay declined: --dry-run" 'install\.sh .*--skip-theme-repos' "$(upd --rebuild --dry-run)"
: >"$UPDATE_LOG"
upd --rebuild --yes >/dev/null
expect_match "declined theme repositories stay declined" '^install .*--skip-theme-repos' "$(cat "$UPDATE_LOG")"
rm "$tmp/upd-state/kaiki/skip-theme-repos"

commit "$co" local
expect "local commits refuse" 1 "$(upd --yes >/dev/null; echo $?)"

# --- repair.sh ---
# Every program it asks or runs is a stub that keeps its state in files; each
# case gets a new state directory. git is the real one, sent to local
# repositories instead of the network. The makepkg stub checks the source
# against the sum in the PKGBUILD, as the real one does.
rp="$tmp/repair"
rstubs="$rp/stubs"
mkdir -p "$rstubs" "$rp/build"
stub() { printf '#!/usr/bin/env bash\nS="$REPAIR_STATE"\n%s\n' "$2" >"$rstubs/$1"; chmod +x "$rstubs/$1"; }
stub qs '[[ "$*" == --private-check-compat ]] || exit 9
case "$(cat "$S/qs")" in
  ok) exit 0 ;;
  qt) echo "COMPATIBILITY WARNING: Quickshell was built against Qt 6.12.0 but the system has updated to Qt 6.12.1 without rebuilding"; exit 1 ;;
  lib) echo "qs: error while loading shared libraries: libcpptrace.so.1: cannot open" >&2; exit 127 ;;
  odd) echo "The following argument was not expected" >&2; exit 109 ;;
esac'
stub pacman 'case "$1" in
  -Qqo) cat "$S/owner" ;;
  -Q) echo "$2 $(cat "$S/installed")" ;;
  -Si) [[ -s "$S/repo" ]] && printf "Repository : extra\nVersion : %s\n" "$(cat "$S/repo")" ;;
  -T) [[ ! -s "$S/missing" ]] || { cat "$S/missing"; exit 127; } ;;
  -S) echo "pacman $*" >>"$S/log" ;;
  -U) shift; [[ "$1" != --noconfirm ]] || shift
    echo "install ${*##*/}" >>"$S/log"; echo ok >"$S/qs" ;;
esac'
stub systemctl 'shift
case "$1" in
  is-active) [[ "$(cat "$S/session")" == up ]] ;;
  show) IFS=: read -r enabled active <"$S/$2"; echo "UnitFileState=$enabled"; echo "ActiveState=$active" ;;
  restart) echo "restart $2" >>"$S/log"; [[ -e "$S/restart-fails" ]] || echo enabled:active >"$S/$2" ;;
esac'
stub kaiki 'case "$*" in
  "anim status") echo "Engine: x (requested=$(cat "$S/engine"), fallback=$(cat "$S/anim"))" ;;
  "anim rebuild-hyprimate") echo "rebuild-hyprimate" >>"$S/log"; echo false >"$S/anim"
    echo "{\"abi_hash\": \"$(cat "$S/hypr-installed")\"}" >"$S/share/kaiki/hyprimate/abi.json" ;;
esac'
stub Hyprland '[[ "$*" == --version ]] && echo "Version ABI string: $(cat "$S/hypr-installed")"'
stub hyprctl '[[ "$*" == version && -s "$S/hypr-running" ]] && echo "Version ABI string: $(cat "$S/hypr-running")"'
# Nothing here has a terminal, so the password is asked for in a window.
stub pkexec '[[ ! -e "$S/no-password" ]] || exit 126
echo "password" >>"$S/log"; exec "$@"'
# Neither helper of the machine the tests run on may be reached.
stub paru 'echo "paru $*" >>"$S/log"; echo ok >"$S/qs"'
stub makepkg '. ./PKGBUILD
echo "$sha256sums  $SRCDEST/quickshell-$pkgver.tar.gz" | sha256sum --check --status 2>/dev/null || exit 1
[[ "$*" == --verifysource ]] && exit 0
[[ "$*" == --packagelist ]] && { echo "$PKGDEST/quickshell-$pkgver-$pkgrel.pkg"; exit 0; }
echo "makepkg $* pkgrel=$pkgrel options=${options[*]}" >>"$S/log"
[[ ! -e "$S/build-fails" ]]'
cp "$stubs/vercmp" "$rstubs/vercmp"

# Quickshell's own repository, and the Arch recipe with the sum of the archive
# git makes from its tag. The second recipe names another archive.
src="$rp/git/quickshell/quickshell"
mkdir -p "$src"
git -C "$src" init -q
commit "$src" main.cpp
git -C "$src" tag v0.3.2
sum="$(git -C "$src" -c tar.tar.gz.command='git archive gzip' archive --format=tar.gz --prefix=quickshell/ v0.3.2 | sha256sum | cut -d' ' -f1)"
recipe="$rp/git/packages/quickshell.git"
mkdir -p "$recipe"
git -C "$recipe" init -q
for tagged in "0.3.2-1 $sum" "0.3.2-7 ${sum//[0-9a-f]/0}"; do
    printf 'pkgname=quickshell\npkgver=0.3.2\npkgrel=%s\nurl=https://git.outfoxxed.me/quickshell/quickshell\nsha256sums=(%s)\n' \
        "$(cut -d' ' -f1 <<<"${tagged##*-}")" "${tagged#* }" >"$recipe/PKGBUILD"
    git -C "$recipe" add -A
    git -C "$recipe" -c user.name=t -c user.email=t@example.invalid commit -qm recipe
    git -C "$recipe" tag "${tagged%% *}"
done

repair_case() { # a new, healthy desktop
    rs="$(mktemp -d "$rp/state.XXXXXX")"
    echo ok >"$rs/qs"; echo up >"$rs/session"; echo false >"$rs/anim"
    echo auto >"$rs/engine"; echo abc_hg_0.8 | tee "$rs/hypr-installed" >"$rs/hypr-running"
    echo quickshell >"$rs/owner"; echo 0.3.2-1 >"$rs/installed"; echo 0.3.2-1 >"$rs/repo"
    echo enabled:active | tee "$rs/kaikid.service" >"$rs/kaiki-shell.service"
    mkdir -p "$rs/share/kaiki/hyprimate"
    echo '{"abi_hash": "abc_hg_0.8"}' >"$rs/share/kaiki/hyprimate/abi.json"
}
rep() {
    REPAIR_STATE="$rs" HOME="$rs" XDG_DATA_HOME="$rs/share" PATH="$rstubs:$PATH" KAIKI_BUILD_ROOT="$rp/build" KAIKI_SETTLE=0 \
        GIT_CONFIG_COUNT=2 \
        GIT_CONFIG_KEY_0="url.$rp/git/packages/.insteadOf" GIT_CONFIG_VALUE_0=https://gitlab.archlinux.org/archlinux/packaging/packages/ \
        GIT_CONFIG_KEY_1="url.$rp/git/quickshell/.insteadOf" GIT_CONFIG_VALUE_1=https://git.outfoxxed.me/quickshell/ \
        "$SCRIPTS/repair.sh" "$@" </dev/null 2>&1
}
rep_log() { cat "$rs/log" 2>/dev/null | tr '\n' '|' || true; }
rep_code() { rep "$@" >/dev/null && echo 0 || echo $?; }

repair_case
expect_match "repair: nothing broken" 'Nothing to repair' "$(rep || true)"
expect "repair: --check on a healthy desktop exits 0" 0 "$(rep_code --check)"
expect "repair: a healthy desktop is left alone" "" "$(rep_log)"
expect "repair: an unknown option exits 2" 2 "$(rep_code --nope)"

echo qt >"$rs/qs"
expect "repair: --check with an old Qt build exits 10" 10 "$(rep_code --check)"
expect_match "repair: the two Qt versions are named" 'Qt 6\.12\.0, the system has Qt 6\.12\.1' "$(rep --check || true)"
expect_match "repair: --dry-run shows the build" '\[dry-run\] rebuild and install quickshell 0\.3\.2-1\.1 ' "$(rep --dry-run || true)"
expect "repair: without an answer it stops" 1 "$(rep_code)"
expect "repair: --check, --dry-run and no answer run nothing" "" "$(rep_log)"
expect_match "repair: Quickshell is rebuilt" 'KaikiDE is repaired' "$(rep --yes || true)"
expect "repair: as a local release, and the shell restarted" \
    "makepkg  pkgrel=1.1 options=!debug|password|install quickshell-0.3.2-1.1.pkg|restart kaiki-shell.service|" "$(rep_log)"
expect "repair: the build directory is removed" "" "$(ls "$rp/build")"

repair_case; echo qt >"$rs/qs"; echo 0.3.2-1.1 >"$rs/installed"
rep --yes >/dev/null || true
expect_match "repair: the next local rebuild counts on" 'pkgrel=1\.2 ' "$(rep_log)"

repair_case; echo qt >"$rs/qs"; echo cli11 >"$rs/missing"
rep --yes >/dev/null || true
expect_match "repair: missing build tools are installed first" '^password\|pacman -S --needed --asdeps --noconfirm cli11\|makepkg ' "$(rep_log)"

repair_case; echo qt >"$rs/qs"; touch "$rs/no-password"
expect "repair: a password that is not given is a failure" 1 "$(rep_code --yes)"
expect "repair: and nothing is installed" "makepkg  pkgrel=1.1 options=!debug|" "$(rep_log)"

# What kaikid reads.
repair_case
expect "repair: --list of a healthy desktop is empty" "" "$(rep --list || true)"
echo qt >"$rs/qs"; echo enabled:failed >"$rs/kaikid.service"
expect "repair: --list names the fault and what to do" \
    $'quickshell\trepair\tQuickshell was built against Qt 6.12.0, the system has Qt 6.12.1\trebuild and install quickshell 0.3.2-1.1 from the Arch recipe (takes minutes, asks for the password), restart the shell' \
    "$(rep --list quickshell hyprimate || true)"
expect "repair: --list succeeds whatever it finds" 0 "$(rep_code --list)"
expect "repair: a name repairs only that" 0 "$(rep_code --yes services)"
expect "repair: and leaves the other fault" "restart kaikid.service|" "$(rep_log)"
expect "repair: an unknown name exits 2" 2 "$(rep_code waybar)"
echo 0.3.2-2 >"$rs/repo"
expect_match "repair: --list marks what only the user can do" $'^quickshell\tmanual\t.*\tthe repositories have' "$(rep --list || true)"
echo quickshell-git >"$rs/owner"; : >"$rs/repo"
expect_match "repair: --list leaves an AUR recipe to the user" $'^quickshell\tmanual\t.*from the AUR' "$(rep --list || true)"

repair_case; echo lib >"$rs/qs"
expect "repair: a missing library is a broken build too" 0 "$(rep_code --yes)"
expect_match "repair: and is rebuilt" '^makepkg ' "$(rep_log)"

repair_case; echo odd >"$rs/qs"
expect "repair: an answer it does not know is not a fault" 0 "$(rep_code --yes)"
expect "repair: and rebuilds nothing" "" "$(rep_log)"

repair_case; echo qt >"$rs/qs"; echo 0.3.2-2 >"$rs/repo"
expect_match "repair: a newer package in the repositories wins" 'pacman -Syu' "$(rep --yes || true)"
expect "repair: which is left to the user" "" "$(rep_log)"
expect "repair: and is not a success" 1 "$(rep_code --yes)"

repair_case; echo qt >"$rs/qs"; echo quickshell-git >"$rs/owner"; : >"$rs/repo"
rep --yes >/dev/null || true
expect "repair: an AUR build goes through the helper" "paru -S --rebuild --noconfirm quickshell-git|restart kaiki-shell.service|" "$(rep_log)"

repair_case; echo qt >"$rs/qs"; touch "$rs/build-fails"
expect "repair: a failed build is a failure" 1 "$(rep_code --yes)"
expect "repair: and does not restart the shell" "makepkg  pkgrel=1.1 options=!debug|" "$(rep_log)"
expect "repair: its build directory is removed too" "" "$(ls "$rp/build")"

repair_case; echo qt >"$rs/qs"; echo 0.3.2-7 | tee "$rs/installed" >"$rs/repo"
expect "repair: a source with another checksum is refused" 1 "$(rep_code --yes)"
expect "repair: and not built" "" "$(rep_log)"

repair_case; echo enabled:failed >"$rs/kaikid.service"
expect "repair: a failed service: --check exits 10" 10 "$(rep_code --check)"
expect "repair: a failed service is repaired" 0 "$(rep_code --yes)"
expect "repair: by a restart" "restart kaikid.service|" "$(rep_log)"
repair_case; echo enabled:failed >"$rs/kaikid.service"; touch "$rs/restart-fails"
expect "repair: a service that stays down is a failure" 1 "$(rep_code --yes)"
repair_case; echo disabled:inactive >"$rs/kaiki-shell.service"
expect "repair: a service the user disabled is no fault" 0 "$(rep_code --check)"
repair_case; echo down >"$rs/session"; echo enabled:inactive >"$rs/kaikid.service"
expect "repair: outside a session services are not expected" 0 "$(rep_code --check)"

repair_case; echo true >"$rs/anim"
expect "repair: hyprimate that cannot be loaded is rebuilt" 0 "$(rep_code --yes)"
expect "repair: by kaiki itself" "rebuild-hyprimate|" "$(rep_log)"
# After an update the old Hyprland runs on, and hyprimate still fits that one.
repair_case; echo abc_hg_0.9 >"$rs/hypr-installed"
expect "repair: hyprimate behind the installed Hyprland is found before the next login" 10 "$(rep_code --check)"
expect "repair: and rebuilt" 0 "$(rep_code --yes)"
echo true >"$rs/anim"
expect_match "repair: once rebuilt it waits for the new Hyprland" 'log out and in.*Nothing to repair' "$(rep --check | tr '\n' ' ')"
: >"$rs/hypr-running"
expect "repair: outside Hyprland that is checked as well" 0 "$(rep_code --check)"
repair_case; echo abc_hg_0.9 >"$rs/hypr-installed"; echo native >"$rs/engine"
expect "repair: with native animations chosen hyprimate is not missed" 0 "$(rep_code --check)"
repair_case; echo abc_hg_0.9 >"$rs/hypr-installed"; mv "$rs/share" "$rs/elsewhere"
expect "repair: hyprimate that was never built is a choice" 0 "$(rep_code --check)"

# --- install.sh: package lists ---
# Dry runs only, in a throwaway HOME, with pacman, paru and kaiki stubbed: the
# pacman stub knows ripgrep and fd as repo packages and fcitx5-im as a group
# (pacman -Si does not find a group, -Sg does); anything else is AUR.
# install.sh refuses to start off Arch, so the cases need an Arch machine.
if [[ -f /etc/arch-release ]]; then
    ih="$tmp/install-home"
    istubs="$tmp/install-stubs"
    mkdir -p "$ih/.config/kaiki" "$istubs"
    printf '#!/usr/bin/env bash\n[[ "$1" == -Si && ( "$2" == ripgrep || "$2" == fd ) ]] || [[ "$1" == -Sg && "$2" == fcitx5-im ]]\n' >"$istubs/pacman"
    printf '#!/usr/bin/env bash\necho "stub paru $*"\n' >"$istubs/paru"
    printf '#!/usr/bin/env bash\necho "stub kaiki $*"\n' >"$istubs/kaiki"
    # No display manager is enabled, whatever this machine has.
    printf '#!/usr/bin/env bash\nexit 1\n' >"$istubs/systemctl"
    chmod +x "$istubs/pacman" "$istubs/paru" "$istubs/kaiki" "$istubs/systemctl"
    inst() { env -u XDG_CONFIG_HOME -u XDG_STATE_HOME HOME="$ih" PATH="$istubs:$PATH" "$SCRIPTS/install.sh" --dry-run "$@" 2>&1; }
    lines() { grep -E "$1" <<<"$2" | tr '\n' '|' || true; }

    out="$(inst --only-packages)"
    expect "no list: nothing to install" "kaiki-install: no package list in $ih/.config/kaiki (pkg_user.lst, pkg_aur.lst); nothing to install|" "$(lines 'kaiki-install: no package' "$out")"
    expect "no list: no pacman or paru call" "" "$(lines 'pacman -S|paru -S' "$out")"

    # makepkg hands --needed to pacman -U, which then skips a package of the same
    # version: a rebuild of an edited checkout would never be installed.
    out="$(inst --yes --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-wine)"
    expect_match "the built package is installed whatever its version" 'makepkg -si --noconfirm\)' "$out"
    expect_match "build tools that are there are not reinstalled" 'pacman -S --needed --noconfirm base-devel' "$out"

    printf '# tools\nripgrep\nfcitx5-im\nmcomix # reader\n\n' >"$ih/.config/kaiki/pkg_user.lst"
    printf 'mcomix\nyay-thing\n-Syu\ntwo words\n' >"$ih/.config/kaiki/pkg_aur.lst"
    out="$(inst --only-packages)"
    expect "default lists are named" "kaiki-install: installing the packages listed in $ih/.config/kaiki/pkg_user.lst $ih/.config/kaiki/pkg_aur.lst|" "$(lines 'installing the packages' "$out")"
    expect "repo packages and groups go to pacman" "[dry-run] sudo pacman -S --needed ripgrep fcitx5-im|" "$(lines 'pacman -S' "$out")"
    expect "AUR packages of both lists go to the helper, once each" "[dry-run] paru -S --needed mcomix yay-thing|" "$(lines 'paru -S' "$out")"
    expect "a line that is not a package name is skipped" "kaiki-install: skipping '-Syu': not a package name|kaiki-install: skipping 'two words': not a package name|" "$(lines 'not a package name' "$out")"
    expect "--only-packages runs nothing else" "" "$(lines 'kaiki deploy|makepkg|theme import' "$out")"

    expect "--skip-aur leaves the AUR names out" "[dry-run] sudo pacman -S --needed ripgrep fcitx5-im|" "$(lines 'pacman -S|paru -S' "$(inst --only-packages --skip-aur)")"

    out="$(inst --skip-pkg --skip-theme-repos --skip-shell --skip-autostart --skip-hyprimate --skip-wine)"
    expect "a full install reads the default lists too" "[dry-run] sudo pacman -S --needed ripgrep fcitx5-im|[dry-run] paru -S --needed mcomix yay-thing|" "$(lines '^\[dry-run\].*(pacman|paru) -S' "$out")"
    expect_match "and goes on to deploy" 'stub kaiki deploy apply --profile=base --dry-run' "$out"

    expect "--skip-user-packages leaves the lists alone (update.sh)" "" "$(lines '^\[dry-run\].*(pacman|paru) -S|installing the packages' "$(inst --skip-user-packages --skip-pkg --skip-theme-repos --skip-shell --skip-autostart --skip-hyprimate --skip-wine)")"

    printf 'fd\n' >"$tmp/mine.lst"
    out="$(inst --only-packages "$tmp/mine.lst")"
    expect "a list given as an argument replaces the default lists" "[dry-run] sudo pacman -S --needed fd|" "$(lines 'pacman -S|paru -S' "$out")"

    mkdir -p "$tmp/xdg/kaiki"
    printf 'yay-thing\n' >"$tmp/xdg/kaiki/pkg_aur.lst"
    out="$(XDG_CONFIG_HOME="$tmp/xdg" HOME="$ih" PATH="$istubs:$PATH" "$SCRIPTS/install.sh" --dry-run --only-packages 2>&1)"
    expect "XDG_CONFIG_HOME is honoured" "[dry-run] paru -S --needed yay-thing|" "$(lines 'pacman -S|paru -S' "$out")"

    # --yes answers questions about packages, never about rc files (ADR-0008).
    deploy_line() { local -x SHELL=/bin/bash; lines 'stub kaiki deploy' "$(inst --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-wine --skip-login "$@")"; }
    expect "--yes leaves bash and TTY1 autostart alone" "stub kaiki deploy apply --profile=base --yes --dry-run|" "$(deploy_line --yes)"
    expect "--yes with --with-shell sets up bash only" "stub kaiki deploy apply --profile=base --with-shell --yes --dry-run|" "$(deploy_line --yes --with-shell)"
    expect "--yes with --with-autostart sets up autostart only" "stub kaiki deploy apply --profile=base --with-autostart --yes --dry-run|" "$(deploy_line --yes --with-autostart)"
    expect_match "--yes names the flags it left out" 'not changed.*--with-shell.*--with-autostart' "$(SHELL=/bin/bash inst --yes --skip-login --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-wine)"

    expect "a list of shells is passed on" "stub kaiki deploy apply --profile=base --with-shell=zsh,fish --yes --dry-run|" "$(deploy_line --yes --with-shell=zsh,fish)"
    left_out() { lines 'not changed' "$(SHELL="$1" ZDOTDIR='' inst --yes --skip-login --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-wine)"; }
    expect "zsh: the file of the login shell is named, and no autostart bash alone reads" "kaiki-install: not changed without its flag: ~/.zshrc (--with-shell)|" "$(left_out /usr/bin/zsh)"
    expect "fish: the same" "kaiki-install: not changed without its flag: ~/.config/fish/conf.d/kaiki.fish (--with-shell)|" "$(left_out /usr/bin/fish)"

    # The login screen is part of the core: on by default, instead of the TTY1
    # autostart, and never over another one or in the way of the install.
    login_run() { inst --yes --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-wine "$@"; }
    out="$(login_run)"
    expect "--yes turns the login screen on" "[dry-run] $istubs/kaiki login enable --yes|" "$(lines 'login enable' "$out")"
    expect "and leaves TTY1 autostart out without naming it" "" "$(lines 'with-autostart' "$out")"
    expect "TTY1 autostart asked for by its flag stays" "stub kaiki deploy apply --profile=base --with-autostart --yes --dry-run|" "$(lines 'stub kaiki deploy' "$(login_run --with-autostart)")"
    expect "--skip-login leaves the text login" "kaiki-install: text login kept; for a graphical one in your theme: kaiki login enable|" "$(lines 'login' "$(login_run --skip-login)")"
    printf '#!/usr/bin/env bash\n[[ "$*" == "is-enabled --quiet display-manager.service" ]]\n' >"$istubs/systemctl"
    expect "another login screen is left alone" "" "$(lines 'dry-run.*login enable' "$(login_run)")"
    expect_match "and the reason is given" 'a login screen is already on' "$(login_run)"
    printf '#!/usr/bin/env bash\nexit 1\n' >"$istubs/systemctl"

    # Wine is an extra: on by default, declined with a flag, and never in the way
    # of the install. The last cases run for real, with sudo stubbed too.
    wine_pkgs="wine wine-mono wine-gecko winetricks gamescope"
    wine_step() { lines ' wine setup|-S .*winetricks' "$(inst --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-shell --skip-autostart "$@")"; }
    expect "--yes installs Wine and sets it up" "[dry-run] sudo pacman -S --needed --noconfirm $wine_pkgs|[dry-run] $istubs/kaiki wine setup|" "$(wine_step --yes)"
    cp "$istubs/pacman" "$tmp/pacman-stub"
    printf '#!/usr/bin/env bash\n[[ "$1" != -Sp ]] || printf "ntsync-autoload\\nmkinitcpio\\nlinux\\nwine\\n"\n' >"$istubs/pacman"
    out="$(inst --yes --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --with-wine)"
    expect "Wine that would bring a kernel is not installed" "" "$(lines '^\[dry-run\].*(pacman|wine setup)' "$out")"
    expect_match "and the reason is given" 'Wine skipped: your kernel' "$out"
    mv "$tmp/pacman-stub" "$istubs/pacman"
    expect "--skip-wine leaves it out" "" "$(lines '^\[dry-run\]' "$(wine_step --yes --skip-wine)")"
    expect_match "--skip-wine says how to get it later" 'sudo pacman -S --needed wine .* && kaiki wine setup' "$(inst --yes --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-wine)"

    printf '#!/usr/bin/env bash\necho "stub sudo $*"\n[[ ! -e "%s/sudo-fails" ]]\n' "$tmp" >"$istubs/sudo"
    printf '#!/usr/bin/env bash\n' >"$istubs/fc-cache"
    printf '#!/usr/bin/env bash\necho "stub kaiki $*"\n[[ "$1" != wine || ! -e "%s/wine-fails" ]]\n' "$tmp" >"$istubs/kaiki"
    chmod +x "$istubs/sudo" "$istubs/fc-cache"
    wine_real() { env -u XDG_CONFIG_HOME -u XDG_STATE_HOME HOME="$ih" PATH="$istubs:$PATH" "$SCRIPTS/install.sh" --yes --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate 2>&1; echo "exit $?"; }
    expect "Wine is installed, then set up" "stub sudo pacman -S --needed --noconfirm $wine_pkgs|stub kaiki wine setup|exit 0|" "$(lines 'sudo pacman|kaiki wine setup$|^exit' "$(wine_real)")"
    touch "$tmp/sudo-fails"
    out="$(wine_real)"
    expect "without its packages Wine is not set up" "" "$(lines 'stub kaiki wine' "$out")"
    expect_match "a failed Wine download does not fail the install" 'retry later with: sudo pacman .* && kaiki wine setup.*exit 0' "$out"
    rm "$tmp/sudo-fails"
    cp "$istubs/kaiki" "$tmp/kaiki-stub"
    printf '#!/usr/bin/env bash\necho "stub kaiki $*"\n[[ "$1" != login ]]\n' >"$istubs/kaiki"
    expect_match "a login screen that fails does not fail the install" 'stub kaiki login enable --yes.*text login stays.*exit 0' "$(wine_real)"
    mv "$tmp/kaiki-stub" "$istubs/kaiki"
    touch "$tmp/wine-fails"
    expect_match "nor does a failed setup" 'retry later with: .*kaiki wine setup.*exit 0' "$(wine_real)"

    # The choice about theme repositories is kept for update.sh, until an install
    # without the flag. Real runs, with every program stubbed.
    mark="$ih/.local/state/kaiki/skip-theme-repos"
    themes_real() { env -u XDG_CONFIG_HOME -u XDG_STATE_HOME HOME="$ih" PATH="$istubs:$PATH" "$SCRIPTS/install.sh" --yes --skip-pkg --skip-user-packages --skip-hyprimate --skip-wine "$@" 2>&1; }
    marked() { [[ -e "$mark" ]] && echo yes || echo no; }
    rm -f "$mark"
    inst --yes --skip-pkg --skip-user-packages --skip-theme-repos --skip-hyprimate --skip-wine >/dev/null
    expect "--dry-run does not record the choice" no "$(marked)"
    expect "--skip-theme-repos imports nothing" "" "$(lines 'theme import' "$(themes_real --skip-theme-repos)")"
    expect "and is remembered" yes "$(marked)"
    expect "it still allows a repository of your own" "stub kaiki theme import https://example.invalid/mine|" "$(lines 'theme import' "$(themes_real --skip-theme-repos --theme-repo=https://example.invalid/mine)")"
    expect "and is remembered with one too" yes "$(marked)"
    expect "an install without the flag imports the base themes" "stub kaiki theme import https://github.com/LapisuZXC/kaiki-theme-base|" "$(lines 'theme import' "$(themes_real)")"
    expect "and forgets the choice" no "$(marked)"

    expect_match "--help names the default lists" 'kaiki/pkg_user\.lst' "$("$SCRIPTS/install.sh" --help)"
else
    echo "skip install.sh package lists: not an Arch machine"
fi

# --- starter Waybar config ---
# A click on the CPU, memory or temperature cell opens something on every
# install: Mission Center is optional, htop is a dependency.
clicks="$(sed -n 's/^ *"on-click": "\(.*missioncenter.*\)",$/\1/p' "$SCRIPTS/../configs/defaults/waybar/config.jsonc")"
expect "three cells open the system monitor" 3 "$(wc -l <<<"$clicks")"
expect "with the same command" 1 "$(sort -u <<<"$clicks" | wc -l)"
click="$(head -n 1 <<<"$clicks")"
wb="$tmp/waybar-stubs"
mkdir -p "$wb"
printf '#!/bin/sh\necho "kitty $*"\n' >"$wb/kitty"
chmod +x "$wb/kitty"
expect "without Mission Center a click opens htop" "kitty -e htop" "$(PATH="$wb" /bin/sh -c "$click" 2>/dev/null || true)"
printf '#!/bin/sh\necho "mission center"\nexit 1\n' >"$wb/missioncenter"
chmod +x "$wb/missioncenter"
expect "with Mission Center a click opens only that" "mission center" "$(PATH="$wb" /bin/sh -c "$click" 2>/dev/null || true)"
expect "htop is a hard dependency" 1 "$(sed -n '/^depends=(/,/^)/p' "$SCRIPTS/../packaging/PKGBUILD" | grep -cx "  'htop'" || true)"

# --- smoke.sh ---
# The gate runs inside a developer's session: kaikid must not reach its bus,
# where it would ask for org.freedesktop.Notifications.
sb="$tmp/smoke-bin"
mkdir -p "$sb"
printf '#!/usr/bin/env bash\necho "$DBUS_SESSION_BUS_ADDRESS" >"%s"\nexit 1\n' "$tmp/smoke-bus" >"$sb/kaiki"
cp "$sb/kaiki" "$sb/kaikid"
chmod +x "$sb/kaiki" "$sb/kaikid"
DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/live/bus" "$SCRIPTS/smoke.sh" "$sb" >/dev/null 2>&1 || true
expect_match "smoke.sh uses a bus of its own" '^unix:path=/.*/run/bus$' "$(cat "$tmp/smoke-bus")"
expect "smoke.sh leaves the session's bus alone" "" "$(grep -F /run/user/live "$tmp/smoke-bus" || true)"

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
