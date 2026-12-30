#!/usr/bin/env bash
# Finds and repairs what a system update breaks in KaikiDE: Quickshell built
# against an older Qt, hyprimate built against an older Hyprland, services that
# are down. A script, not a kaiki command, because it must work when the rest
# does not, and because it installs a package.
#
# To add a repair: write check_<name>, which prints what is wrong (nothing when
# all is well), plan_<name> and fix_<name>, and add <name> to REPAIRS.
set -euo pipefail

# In this order: the shell service cannot stay up on a broken Quickshell.
REPAIRS=(quickshell services hyprimate)
SERVICES=(kaikid.service kaiki-shell.service)
ARCH_PACKAGING="https://gitlab.archlinux.org/archlinux/packaging/packages"
NOCONFIRM=()
LIST=0
# kaikid names the kaiki it belongs to; a user service may not have it in PATH.
KAIKI="${KAIKI_BIN:-kaiki}"

usage() {
    cat <<'EOF'
Usage: ./scripts/repair.sh [options] [name...]

Find and repair what a system update breaks in KaikiDE:
  quickshell   built against another Qt than the installed one: rebuilt
  services     kaikid or kaiki-shell is down: restarted
  hyprimate    built against another Hyprland than the installed one: rebuilt
With names, only those are looked at.

Options:
  --check      Only report (exit 0: nothing is broken, 10: something is)
  --dry-run    Report and show the planned steps; change nothing
  --list       Report for programs (kaikid): a line for each fault with its name,
               "repair" or "manual", what is wrong and what to do, tab-separated
  --yes        Do not ask for confirmation (passes --noconfirm to pacman)
  -h, --help   Show this help
EOF
}

say() { echo "kaiki-repair: $*"; }
warn() { echo "kaiki-repair: $*" >&2; }

# Without a terminal (the Repair button) sudo has nowhere to ask for the
# password; pkexec asks in a window of the desktop.
as_root() {
    if [[ -t 0 ]]; then
        sudo "$@"
    else
        pkexec "$@"
    fi
}

# --- quickshell ---
qs_package() { pacman -Qqo "$(command -v qs)" 2>/dev/null; }
installed_version() { pacman -Q "$1" | cut -d' ' -f2; }
repo_version() { LC_ALL=C pacman -Si "$1" 2>/dev/null | awk '$1 == "Version" && !seen++ { print $3 }' || true; }

check_quickshell() {
    local out status=0
    if ! command -v qs >/dev/null; then
        echo "Quickshell is not installed"
        return
    fi
    # Quickshell's own test, meant for packaging hooks: it exits before it
    # opens a window or needs a display.
    out="$(timeout 20 qs --private-check-compat 2>&1)" || status=$?
    if [[ "$status" -eq 0 ]]; then
        return
    fi
    if [[ "$out" =~ built\ against\ Qt\ ([0-9.]+).*updated\ to\ Qt\ ([0-9.]+) ]]; then
        echo "Quickshell was built against Qt ${BASH_REMATCH[1]}, the system has Qt ${BASH_REMATCH[2]}"
    elif [[ "$out" == *"error while loading shared libraries"* || "$out" == *"symbol lookup error"* ]]; then
        echo "Quickshell does not start: ${out%%$'\n'*}"
    else
        warn "cannot tell whether Quickshell fits the installed Qt: ${out%%$'\n'*}"
    fi
}

# A release between the installed one and the next of Arch (1 -> 1.1 -> 1.2),
# so that pacman replaces the local build as soon as Arch ships its own.
local_release() {
    local rel="${1##*-}"
    if [[ "$rel" == *.* ]]; then
        echo "${rel%%.*}.$((${rel#*.} + 1))"
    else
        echo "$rel.1"
    fi
}

# A plan that starts with "by hand:" is one this script leaves to the user.
plan_quickshell() {
    local pkg version repo
    if ! pkg="$(qs_package)"; then
        echo "by hand: no package owns qs; install it: sudo pacman -S quickshell"
        return
    fi
    version="$(installed_version "$pkg")"
    repo="$(repo_version "$pkg")"
    if [[ -z "$repo" ]]; then
        # An AUR recipe is anyone's: it is read before it is built, which a
        # button cannot do.
        if [[ "$LIST" -eq 1 ]]; then
            echo "by hand: $pkg is from the AUR; rebuild it with paru or yay: -S --rebuild $pkg"
        else
            echo "rebuild $pkg with the AUR helper, restart the shell"
        fi
    elif [[ "$(vercmp "$repo" "$version")" -gt 0 ]]; then
        echo "by hand: the repositories have $pkg $repo; update the system: sudo pacman -Syu"
    else
        echo "rebuild and install $pkg ${version%-*}-$(local_release "$version") from the Arch recipe (takes minutes, asks for the password), restart the shell"
    fi
}

fix_quickshell() {
    local pkg version repo
    if ! pkg="$(qs_package)"; then
        warn "no package owns qs; install it: sudo pacman -S quickshell"
        return 1
    fi
    version="$(installed_version "$pkg")"
    repo="$(repo_version "$pkg")"
    if [[ -z "$repo" ]]; then
        rebuild_from_aur "$pkg" || return 1
    elif [[ "$(vercmp "$repo" "$version")" -gt 0 ]]; then
        # Installing that one package alone would be a partial upgrade, which
        # Arch does not support and which breaks things in just this way.
        warn "the repositories have $pkg $repo; update the system: sudo pacman -Syu"
        return 1
    else
        # /var/tmp, because /tmp is memory on Arch and the build is large.
        # A subshell, so that its trap cleans up however the build ends.
        (
            build="$(mktemp -d "${KAIKI_BUILD_ROOT:-/var/tmp}/kaiki-repair.XXXXXX")" || exit 1
            trap 'rm -rf -- "${build:?}"' EXIT
            rebuild_from_arch "$pkg" "$version" "$build"
        ) || return 1
    fi
    if [[ -n "$(check_quickshell)" ]]; then
        return 1
    fi
    # The running shell still has the old build loaded.
    if service_expected kaiki-shell.service; then
        systemctl --user restart kaiki-shell.service
    fi
}

rebuild_from_aur() {
    local helper
    for helper in paru yay; do
        if command -v "$helper" >/dev/null; then
            "$helper" -S --rebuild "${NOCONFIRM[@]}" "$1"
            return
        fi
    done
    warn "$1 is not in the Arch repositories, and there is no paru or yay to rebuild it"
    return 1
}

# Every step says "|| return" itself: bash ignores set -e in a function whose
# result is tested.
rebuild_from_arch() { # package, installed version, build directory
    local pkg="$1" version="$2" dir="$3" rel tag
    # Arch tags a recipe with its version, without what a local rebuild added;
    # the ":" of an epoch cannot be in a tag.
    rel="${version##*-}"
    tag="${version%-*}-${rel%%.*}"
    tag="${tag//:/-}"
    git -c advice.detachedHead=false clone --quiet --depth 1 --branch "$tag" "$ARCH_PACKAGING/$pkg.git" "$dir/recipe" || return 1
    cd "$dir/recipe" || return 1
    # No debug package: it would be installed too.
    sed -i "s/^pkgrel=.*/pkgrel=$(local_release "$version")/" PKGBUILD || return 1
    echo "options+=(!debug)" >>PKGBUILD || return 1
    # Set here, because makepkg.conf may send them elsewhere.
    export SRCDEST="$dir/recipe" PKGDEST="$dir/recipe" BUILDDIR="$dir/build" TMPDIR="$dir"
    CMAKE_BUILD_PARALLEL_LEVEL="$(build_jobs)"
    export CMAKE_BUILD_PARALLEL_LEVEL
    if ! makepkg --verifysource; then
        say "the downloaded source is not the one the recipe names; making that archive from git"
        source_from_git || return 1
        makepkg --verifysource || return 1
    fi
    install_build_tools || return 1
    makepkg || return 1
    local built
    mapfile -t built < <(makepkg --packagelist)
    as_root pacman -U "${NOCONFIRM[@]}" "${built[@]}"
}

# They stay installed, marked as dependencies: the next rebuild then asks for
# the password once, not twice.
install_build_tools() {
    local missing
    mapfile -t missing < <(
        # shellcheck disable=SC1091 # the recipe, which makepkg sources as well
        . ./PKGBUILD
        # shellcheck disable=SC2154 # the lists come from it
        pacman -T "${depends[@]}" "${makedepends[@]}"
    )
    if [[ ${#missing[@]} -gt 0 ]]; then
        as_root pacman -S --needed --asdeps "${NOCONFIRM[@]}" "${missing[@]}"
    fi
}

# Quickshell's site makes its archives on request, and once changed how: the
# same files, another checksum. The archive git makes from the tag has the
# checksum of the recipe. makepkg still verifies it, so this cannot bring in
# other content.
source_from_git() {
    (
        # shellcheck disable=SC1091 # the recipe, which makepkg sources as well
        . ./PKGBUILD
        # shellcheck disable=SC2154 # url, pkgname and pkgver come from it
        git -c advice.detachedHead=false clone --quiet --depth 1 --branch "v$pkgver" "$url" ../source || exit 1
        git -C ../source -c tar.tar.gz.command='git archive gzip' archive --format=tar.gz --prefix="$pkgname/" "v$pkgver" >"$pkgname-$pkgver.tar.gz"
    )
}

# One C++ job can take 1.5 GB: as many as fit in the free memory, so that the
# build does not push the desktop it repairs out of memory.
build_jobs() {
    local jobs
    jobs="$(awk '$1 == "MemAvailable:" { print int($2 / 1572864) }' /proc/meminfo)"
    if [[ "$jobs" -gt "$(nproc)" ]]; then
        jobs="$(nproc)"
    fi
    echo "$((jobs > 0 ? jobs : 1))"
}

# --- services ---
service_state() { # unit, property
    systemctl --user show "$1" --property="$2" 2>/dev/null | sed -n "s/^$2=//p"
}

# A service is only missed inside a graphical session, and only when the user
# has it enabled.
service_expected() {
    systemctl --user is-active --quiet graphical-session.target 2>/dev/null &&
        [[ "$(service_state "$1" UnitFileState)" == enabled ]]
}

services_down() {
    local unit
    for unit in "${SERVICES[@]}"; do
        if service_expected "$unit" && [[ "$(service_state "$unit" ActiveState)" != active ]]; then
            echo "$unit"
        fi
    done
}

check_services() {
    local down
    down="$(services_down)"
    if [[ -n "$down" ]]; then
        echo "not running: ${down//$'\n'/, }"
    fi
}

plan_services() { echo "restart what is down"; }

fix_services() {
    local unit
    for unit in $(services_down); do
        # A unit that failed too often in a row refuses to start until reset.
        systemctl --user reset-failed "$unit" 2>/dev/null || true
        systemctl --user restart "$unit" || true
    done
    # Long enough for a service that dies at once to show it.
    sleep "${KAIKI_SETTLE:-3}"
    if [[ -n "$(services_down)" ]]; then
        warn "still down; see why: journalctl --user -u kaikid -u kaiki-shell -n 50"
        return 1
    fi
}

# --- hyprimate ---
abi_string() { sed -n 's/^Version ABI string: *//p'; }

check_hyprimate() {
    local stamp status installed running
    stamp="${XDG_DATA_HOME:-$HOME/.local/share}/kaiki/hyprimate/abi.json"
    # Without a stamp it was never built: native animations are then a choice.
    if [[ ! -f "$stamp" ]] || ! command -v Hyprland >/dev/null; then
        return
    fi
    status="$("$KAIKI" anim status 2>/dev/null || true)"
    if [[ "$status" == *"requested=native"* ]]; then
        return
    fi
    # Compared with the installed Hyprland, not the running one: after an update
    # the old one runs on, and hyprimate would only fail at the next login.
    installed="$(Hyprland --version 2>/dev/null | abi_string || true)"
    if [[ -n "$installed" ]] && ! grep -qF "\"$installed\"" "$stamp"; then
        echo "hyprimate was built for another Hyprland than the installed one; native animations replace it from the next login, if not already"
        return
    fi
    running="$(hyprctl version 2>/dev/null | abi_string || true)"
    if [[ -z "$running" ]]; then
        return
    fi
    if [[ "$running" != "$installed" ]]; then
        warn "Hyprland was updated: log out and in to run the new one"
    elif [[ "$status" == *"fallback=true"* ]]; then
        echo "hyprimate cannot be loaded, native animations are used instead"
    fi
}

plan_hyprimate() { echo "kaiki anim rebuild-hyprimate (takes minutes)"; }

fix_hyprimate() { "$KAIKI" anim rebuild-hyprimate; }

main() {
    local check=0 dry_run=0 yes=0 only=()
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --check) check=1 ;;
            --list) LIST=1 ;;
            --dry-run | -n) dry_run=1 ;;
            --yes | -y) yes=1; NOCONFIRM=(--noconfirm) ;;
            -h | --help) usage; return 0 ;;
            *)
                if [[ "$1" == -* || " ${REPAIRS[*]} " != *" $1 "* ]]; then
                    echo "repair.sh: unknown option or name $1" >&2
                    usage >&2
                    return 2
                fi
                only+=("$1")
                ;;
        esac
        shift
    done
    if [[ "${EUID:-$(id -u)}" -eq 0 ]]; then
        echo "repair.sh: run as a regular user (do not use sudo or root); makepkg forbids root." >&2
        return 1
    fi
    if ! command -v pacman >/dev/null; then
        echo "repair.sh: pacman not found; Arch Linux is required." >&2
        return 1
    fi

    local name problem plan broken=()
    for name in "${REPAIRS[@]}"; do
        if [[ ${#only[@]} -gt 0 && " ${only[*]} " != *" $name "* ]]; then
            continue
        fi
        problem="$("check_$name")"
        if [[ "$LIST" -eq 1 ]]; then
            if [[ -n "$problem" ]]; then
                plan="$("plan_$name")"
                case "$plan" in
                    "by hand: "*) printf '%s\tmanual\t%s\t%s\n' "$name" "$problem" "${plan#by hand: }" ;;
                    *) printf '%s\trepair\t%s\t%s\n' "$name" "$problem" "$plan" ;;
                esac
            fi
            continue
        fi
        if [[ -z "$problem" ]]; then
            say "$name: ok"
            continue
        fi
        broken+=("$name")
        say "$name: $problem"
        if [[ "$dry_run" -eq 1 ]]; then
            echo "[dry-run] $("plan_$name")"
        else
            say "  repair: $("plan_$name")"
        fi
    done
    if [[ "$LIST" -eq 1 ]]; then
        return 0
    fi
    if [[ ${#broken[@]} -eq 0 ]]; then
        echo "Nothing to repair."
        return 0
    fi
    if [[ "$check" -eq 1 ]]; then
        return 10
    fi
    if [[ "$dry_run" -eq 1 ]]; then
        return 0
    fi
    if [[ "$yes" -eq 0 ]]; then
        local ans
        if ! read -r -p "Repair now? [Y/n] " ans; then
            echo "repair.sh: no answer; nothing changed" >&2
            return 1
        fi
        if [[ "$ans" =~ ^[Nn] ]]; then
            echo "Nothing changed."
            return 0
        fi
    fi

    local failed=()
    for name in "${broken[@]}"; do
        # An earlier repair can have cured this one too.
        if [[ -z "$("check_$name")" ]]; then
            continue
        fi
        say "repairing $name"
        if ! "fix_$name" || [[ -n "$("check_$name")" ]]; then
            failed+=("$name")
        fi
    done
    if [[ ${#failed[@]} -gt 0 ]]; then
        echo "repair.sh: not repaired: ${failed[*]}" >&2
        return 1
    fi
    echo "KaikiDE is repaired."
}

main "$@"; exit $?
