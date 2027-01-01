#!/usr/bin/env bash
# HyDE-style Arch Linux bootstrap installer for KaikiDE.
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd -- "$SCRIPT_DIR/.." && pwd)"

YES=0
DRY_RUN=0
SKIP_PKG=0
SKIP_AUR=0
ONLY_PACKAGES=0
SKIP_USER_PKGS=0
PROFILE="base"
PKG_LIST=""
# Theme repositories imported after deploy, as HyDE keeps its theme galleries.
# KaikiDE itself has kage alone, so that a machine without a network has a theme;
# some of the other art cannot ship in it at all (see "Assets and licenses" in
# CONTRIBUTING.md). kaiki-theme-base (shiro, yomi) belongs to a clean install; kaiki-theme-extra (fan themes) is opt-in with --theme-repo=.
THEME_REPOS=("https://github.com/LapisuZXC/kaiki-theme-base")
SKIP_THEME_REPOS=0
# Opt-in steps: ask (prompt), yes (--with-*), no (--skip-*). Without a prompt
# (--yes) the login screen is turned on, hyprimate is built, Wine is installed and
# the two steps that edit rc files are left out.
HYPRIMATE="ask"
WINE="ask"
SHELL_SETUP="ask"
SHELL_FLAG="--with-shell"
AUTOSTART="ask"
LOGIN="ask"

usage() {
    cat <<'EOF'
Usage: ./scripts/install.sh [options] [pkg_user.lst]

Extra packages: with no list given, the names in ~/.config/kaiki/pkg_user.lst
and ~/.config/kaiki/pkg_aur.lst are installed when the files exist
($XDG_CONFIG_HOME is honoured). They hold your own packages and the ones that
config packs recorded (kaiki pack apply). A list given as an argument is
installed instead of them.

Options:
  --yes               Non-interactive confirmation (passes --noconfirm to pacman/makepkg).
                      Leaves the files of your shell alone: add --with-shell
                      and --with-autostart to set them up
  --dry-run           Print planned commands and pass --dry-run to kaiki deploy apply
  --profile=LIST      Deploy profile(s): base (default; extras is deprecated and does nothing)
  --skip-pkg          Skip building/installing packaging/PKGBUILD via makepkg
  --skip-aur          Skip installing AUR packages from the package lists
  --only-packages     Install the package lists and stop: no build, no deploy
  --skip-user-packages  Do not install the package lists (update.sh passes this)
  --skip-theme-repos  Do not import theme repositories (kaiki-theme-base: Shiro and Yomi);
                      update.sh keeps to it until an install without this flag
  --theme-repo=URL    Also import this theme repository, e.g.
                      https://github.com/LapisuZXC/kaiki-theme-extra (fan themes)
  --with-shell        Set up your login shell (bash, zsh or fish) with Starship without asking
  --with-shell=LIST   Set up these shells instead, e.g. --with-shell=zsh,fish
  --skip-shell        Leave the files of your shells alone
  --with-autostart    Start Hyprland on TTY1 login (edits ~/.bash_profile) without asking
  --skip-autostart    Leave ~/.bash_profile alone; start Hyprland yourself
  --with-login        Turn on the graphical login screen (SDDM) without asking
  --skip-login        Keep the text login
  --with-hyprimate    Build hyprimate physics animations without asking
  --skip-hyprimate    Do not build hyprimate (native Hyprland animations are used)
  --with-wine         Install Wine and prepare ~/.wine for Windows programs without asking
  --skip-wine         Do not install Wine
  -h, --help          Show this help
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --yes|-y)       YES=1 ;;
        --dry-run|-n)   DRY_RUN=1 ;;
        --skip-pkg)     SKIP_PKG=1 ;;
        --skip-aur)     SKIP_AUR=1 ;;
        --only-packages) ONLY_PACKAGES=1 ;;
        --skip-user-packages) SKIP_USER_PKGS=1 ;;
        --skip-theme-repos) THEME_REPOS=(); SKIP_THEME_REPOS=1 ;;
        --theme-repo=*) THEME_REPOS+=("${1#*=}") ;;
        --with-shell)   SHELL_SETUP="yes" ;;
        --with-shell=*) SHELL_SETUP="yes"; SHELL_FLAG="$1" ;;
        --skip-shell)   SHELL_SETUP="no" ;;
        --with-autostart) AUTOSTART="yes" ;;
        --skip-autostart) AUTOSTART="no" ;;
        --with-login)   LOGIN="yes" ;;
        --skip-login)   LOGIN="no" ;;
        --with-hyprimate) HYPRIMATE="yes" ;;
        --skip-hyprimate) HYPRIMATE="no" ;;
        --with-wine)    WINE="yes" ;;
        --skip-wine)    WINE="no" ;;
        --profile=*)    PROFILE="${1#*=}" ;;
        --profile)      shift; [[ $# -gt 0 ]] || { usage >&2; exit 2; }; PROFILE="$1" ;;
        -h|--help)      usage; exit 0 ;;
        -*)             echo "install.sh: unknown option $1" >&2; usage >&2; exit 2 ;;
        *)
            if [[ -n "$PKG_LIST" ]]; then
                echo "install.sh: unexpected extra argument $1" >&2
                exit 2
            fi
            PKG_LIST="$1"
            ;;
    esac
    shift
done

if [[ "${EUID:-$(id -u)}" -eq 0 ]]; then
    echo "install.sh: run as a regular user (do not use sudo or root); makepkg forbids root." >&2
    exit 1
fi

if [[ ! -f /etc/arch-release ]]; then
    echo "install.sh: /etc/arch-release not found; Arch Linux is required." >&2
    exit 1
fi

run_cmd() {
    if [[ "$DRY_RUN" -eq 1 ]]; then
        printf '[dry-run] %s\n' "$*"
        return 0
    fi
    "$@"
}

PACMAN_FLAGS=(--needed)
# No --needed here: makepkg hands it to pacman -U, which then skips a build of
# the version that is installed, so update.sh --rebuild and a second build of an
# edited checkout would change nothing. -s installs only missing packages anyway.
MAKEPKG_FLAGS=(-si)
if [[ "$YES" -eq 1 ]]; then
    PACMAN_FLAGS+=(--noconfirm)
    MAKEPKG_FLAGS+=(--noconfirm)
fi

if command -v lspci >/dev/null 2>&1 && lspci 2>/dev/null | grep -qi 'nvidia'; then
    echo "kaiki-install: NVIDIA GPU detected — ensure nvidia-open/nvidia-dkms and nvidia_drm.modeset=1 are configured."
fi

if [[ "$SKIP_PKG" -eq 0 && "$ONLY_PACKAGES" -eq 0 ]]; then
    # cmake builds hyprimate; it is cheap to install even if that step is skipped.
    run_cmd sudo pacman -S "${PACMAN_FLAGS[@]}" base-devel go git cmake
    # The PKGBUILD builds from a source tarball; make it from this checkout so the
    # package matches what is on disk, uncommitted edits included. The package
    # carries this checkout's version (scripts/version.sh): 0.1.0 on a release
    # tag, 0.1.0.r5.g<hash> five commits later, so two different builds never
    # share a version. It is built in a scratch dir from a copy of the PKGBUILD
    # with that pkgver, leaving packaging/ untouched; SRCDEST points makepkg at
    # the tarball even when makepkg.conf sets another source cache.
    pkg_version="$("$REPO_ROOT/scripts/version.sh")"
    echo "kaiki-install: building kaiki-de ${pkg_version}"
    if [[ "$DRY_RUN" -eq 1 ]]; then
        printf '[dry-run] KAIKI_PKGVER=%q %q <scratch-dir>\n' "$pkg_version" "$REPO_ROOT/scripts/source-tarball.sh"
        printf '[dry-run] (cd <scratch-dir> && SRCDEST=<scratch-dir> makepkg %s)  # PKGBUILD with pkgver=%s\n' "${MAKEPKG_FLAGS[*]}" "$pkg_version"
    else
        pkg_build="$(mktemp -d)"
        trap 'rm -rf "$pkg_build"' EXIT
        sed "s/^pkgver=.*/pkgver=${pkg_version}/" "$REPO_ROOT/packaging/PKGBUILD" >"$pkg_build/PKGBUILD"
        KAIKI_PKGVER="$pkg_version" "$REPO_ROOT/scripts/source-tarball.sh" "$pkg_build" >/dev/null
        (
            cd "$pkg_build"
            SRCDEST="$pkg_build" makepkg "${MAKEPKG_FLAGS[@]}"
        )
    fi
fi

detect_aur_helper() {
    if command -v paru >/dev/null 2>&1; then
        echo paru
    elif command -v yay >/dev/null 2>&1; then
        echo yay
    fi
}

bootstrap_paru() {
    if [[ "$DRY_RUN" -eq 1 ]]; then
        printf '[dry-run] bootstrap paru-bin from AUR\n'
        return 0
    fi
    local tmp_dir
    tmp_dir="$(mktemp -d)"
    trap 'rm -rf "$tmp_dir"' RETURN
    git clone --depth=1 https://aur.archlinux.org/paru-bin.git "$tmp_dir/paru-bin"
    (
        cd "$tmp_dir/paru-bin"
        makepkg "${MAKEPKG_FLAGS[@]}"
    )
}

# The lists to install: the one given, else the two under ~/.config/kaiki.
# kaiki pack apply records a pack's packages there (pkg_aur.lst for its AUR
# names) and never installs them itself, so this is where they get installed.
KAIKI_CONFIG_DIR="${XDG_CONFIG_HOME:-$HOME/.config}/kaiki"
PKG_LISTS=()
if [[ -n "$PKG_LIST" ]]; then
    if [[ ! -f "$PKG_LIST" ]]; then
        echo "install.sh: package list not found: $PKG_LIST" >&2
        exit 1
    fi
    PKG_LISTS=("$PKG_LIST")
elif [[ "$SKIP_USER_PKGS" -eq 0 ]]; then
    for list in "$KAIKI_CONFIG_DIR/pkg_user.lst" "$KAIKI_CONFIG_DIR/pkg_aur.lst"; do
        if [[ -f "$list" ]]; then
            PKG_LISTS+=("$list")
        fi
    done
fi

if [[ ${#PKG_LISTS[@]} -eq 0 && "$ONLY_PACKAGES" -eq 1 ]]; then
    echo "kaiki-install: no package list in $KAIKI_CONFIG_DIR (pkg_user.lst, pkg_aur.lst); nothing to install"
fi

if [[ ${#PKG_LISTS[@]} -gt 0 ]]; then
    echo "kaiki-install: installing the packages listed in ${PKG_LISTS[*]}"
    mapfile -t listed_pkgs < <(sed -e 's/#.*//' -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//' -e '/^$/d' "${PKG_LISTS[@]}" | awk '!seen[$0]++')
    # The names end up on a sudo pacman command line, so only package names
    # get there (PKGBUILD(5)): never a line that pacman would read as an option.
    user_pkgs=()
    for pkg in "${listed_pkgs[@]}"; do
        if [[ "$pkg" =~ ^[a-z0-9@_+][a-z0-9@._+-]*$ ]]; then
            user_pkgs+=("$pkg")
        else
            echo "kaiki-install: skipping '$pkg': not a package name" >&2
        fi
    done
    # A name pacman knows is a repo package whichever list it is in; the rest
    # go to the AUR helper. -Si does not find a package group (fcitx5-im),
    # -Sg does.
    repo_pkgs=()
    aur_pkgs=()
    for pkg in "${user_pkgs[@]}"; do
        if pacman -Si "$pkg" >/dev/null 2>&1 || pacman -Sg "$pkg" >/dev/null 2>&1; then
            repo_pkgs+=("$pkg")
        else
            aur_pkgs+=("$pkg")
        fi
    done

    # These are extras: one that fails to install (a name gone from the AUR,
    # no network) must not stop the install before deploy. --only-packages has
    # nothing else to do, so there the failure is the exit status.
    extras_failed=0
    if [[ ${#repo_pkgs[@]} -gt 0 ]]; then
        run_cmd sudo pacman -S "${PACMAN_FLAGS[@]}" "${repo_pkgs[@]}" || extras_failed=1
    fi
    if [[ ${#aur_pkgs[@]} -gt 0 && "$SKIP_AUR" -eq 0 ]]; then
        helper="$(detect_aur_helper)"
        if [[ -z "$helper" ]]; then
            if [[ "$YES" -eq 1 || "$DRY_RUN" -eq 1 ]]; then
                bootstrap_paru
                helper="paru"
            else
                read -r -p "Install paru AUR helper for (${aur_pkgs[*]})? [y/N] " ans || ans=""
                if [[ "$ans" =~ ^[Yy]$ ]]; then
                    bootstrap_paru
                    helper="paru"
                fi
            fi
        fi
        if [[ -n "${helper:-}" ]]; then
            run_cmd "$helper" -S "${PACMAN_FLAGS[@]}" "${aur_pkgs[@]}" || extras_failed=1
        else
            echo "kaiki-install: skipping AUR packages (${aur_pkgs[*]}) without paru/yay." >&2
        fi
    fi
    if [[ "$extras_failed" -eq 1 ]]; then
        echo "kaiki-install: some packages of ${PKG_LISTS[*]} were not installed; fix the list and run: ./scripts/install.sh --only-packages" >&2
        if [[ "$ONLY_PACKAGES" -eq 1 ]]; then
            exit 1
        fi
    fi
fi

if command -v fc-cache >/dev/null 2>&1; then
    run_cmd fc-cache -f
fi

if [[ "$ONLY_PACKAGES" -eq 1 ]]; then
    exit 0
fi

# want <ask|yes|no> <question>: --yes and --dry-run take the default (yes) without asking.
want() {
    case "$1" in
        yes) return 0 ;;
        no)  return 1 ;;
    esac
    if [[ "$YES" -eq 1 || "$DRY_RUN" -eq 1 ]]; then
        return 0
    fi
    local ans
    read -r -p "$2 [Y/n] " ans
    [[ ! "$ans" =~ ^[Nn] ]]
}

# The login screen is part of KaikiDE (ADR-0008). It is asked for here because it
# replaces the TTY1 autostart, and set up after deploy, which it takes its look from.
login_note=""
if [[ "$LOGIN" == "ask" ]] && systemctl is-enabled --quiet display-manager.service 2>/dev/null; then
    LOGIN="no"
    login_note="a login screen is already on, left as it is; see: kaiki login status"
fi
if want "$LOGIN" "Turn on the graphical login screen in your theme from the next boot? (uses sudo; undo with: kaiki login disable)"; then
    LOGIN="yes"
    [[ "$AUTOSTART" != "ask" ]] || AUTOSTART="no"
else
    LOGIN="no"
fi

DEPLOY_ARGS=(deploy apply "--profile=$PROFILE")
# kaiki sets up the login shell, so the question names the file of that one.
LOGIN_SHELL="$(basename -- "${SHELL:-bash}")"
case "$LOGIN_SHELL" in
    zsh)  shell_file="${ZDOTDIR:-~}/.zshrc"; shell_question="Set up zsh with the Starship prompt? (edits $shell_file)" ;;
    fish) shell_file="~/.config/fish/conf.d/kaiki.fish"; shell_question="Set up fish with the Starship prompt? (adds $shell_file)" ;;
    *)    LOGIN_SHELL="bash"; shell_file="~/.bashrc"; shell_question="Set up bash with oh-my-bash and the Starship prompt? (edits $shell_file)" ;;
esac
# Only bash reads ~/.bash_profile.
if [[ "$LOGIN_SHELL" != "bash" && "$AUTOSTART" == "ask" ]]; then
    AUTOSTART="no"
fi
# Shell rc files and session autostart change only with consent (ADR-0008), and
# --yes is not that consent: whoever passes it never saw the question.
if [[ "$YES" -eq 1 ]]; then
    left_out=()
    if [[ "$SHELL_SETUP" == "ask" ]]; then
        SHELL_SETUP="no"
        left_out+=("$shell_file (--with-shell)")
    fi
    if [[ "$AUTOSTART" == "ask" ]]; then
        AUTOSTART="no"
        left_out+=("~/.bash_profile (--with-autostart)")
    fi
    if [[ ${#left_out[@]} -gt 0 ]]; then
        echo "kaiki-install: not changed without its flag: ${left_out[*]}"
    fi
fi
if want "$SHELL_SETUP" "$shell_question"; then
    DEPLOY_ARGS+=("$SHELL_FLAG")
fi
if want "$AUTOSTART" "Start Hyprland automatically when you log in on TTY1? (edits ~/.bash_profile)"; then
    DEPLOY_ARGS+=(--with-autostart)
fi
if [[ "$YES" -eq 1 ]]; then
    DEPLOY_ARGS+=(--yes)
fi
if [[ "$DRY_RUN" -eq 1 ]]; then
    DEPLOY_ARGS+=(--dry-run)
fi

# login_step <kaiki>: a failure leaves the text login and never fails the install.
login_step() {
    if [[ "$LOGIN" != "yes" ]]; then
        echo "kaiki-install: ${login_note:-text login kept; for a graphical one in your theme: kaiki login enable}"
    elif run_cmd "$1" login enable --yes; then
        echo "kaiki-install: the login screen starts at the next boot; undo with: kaiki login disable"
    else
        echo "kaiki-install: the text login stays; log in on TTY1 and run: uwsm start hyprland-uwsm.desktop. Retry with: kaiki login enable" >&2
    fi
}

# wine_step <kaiki>: Wine ships by default (ADR-0015) but stays an extra. It is
# not a dependency of the package, so it can be removed, and a failure here
# never fails the install.
WINE_PKGS=(wine wine-mono wine-gecko winetricks gamescope)
# Arch's wine depends on NTSYNC-MODULE, which its own kernels provide. On another
# kernel pacman would satisfy that with a second one and rebuild the initramfs,
# which KaikiDE never does (ADR-0008).
wine_brings_kernel() {
    local plan
    plan="$(pacman -Sp --needed --print-format '%n' "${WINE_PKGS[@]}" 2>/dev/null || true)"
    grep -qE '^linux(-(lts|zen|hardened|rt|rt-lts))?$' <<<"$plan"
}
wine_step() {
    local by_hand="sudo pacman -S --needed ${WINE_PKGS[*]} && kaiki wine setup"
    if ! want "$WINE" "Install Wine to run Windows programs? Downloads ~200-360 MB, uses ~1.5 GB. Wine is not a sandbox: such a program can read and change your files."; then
        echo "kaiki-install: Wine skipped; install it any time with: $by_hand"
    elif wine_brings_kernel; then
        echo "kaiki-install: Wine skipped: your kernel does not provide NTSYNC-MODULE, so pacman would install another kernel with it. If you want that, run: $by_hand" >&2
    elif ! run_cmd sudo pacman -S "${PACMAN_FLAGS[@]}" "${WINE_PKGS[@]}" || ! run_cmd "$1" wine setup; then
        echo "kaiki-install: Wine is not ready; retry later with: $by_hand" >&2
    fi
}

KAIKI_BIN="$(command -v kaiki || true)"
if [[ -z "$KAIKI_BIN" ]]; then
    if [[ "$DRY_RUN" -eq 1 ]]; then
        printf '[dry-run] kaiki %s\n' "${DEPLOY_ARGS[*]}"
        for repo in "${THEME_REPOS[@]}"; do
            printf '[dry-run] kaiki theme import %s\n' "$repo"
        done
        login_step kaiki
        wine_step kaiki
        if [[ "$HYPRIMATE" != "no" ]]; then
            printf '[dry-run] kaiki anim build-hyprimate && kaiki anim apply --quiet\n'
        fi
        exit 0
    fi
    echo "install.sh: kaiki binary not found in PATH after packaging step." >&2
    exit 1
fi

"$KAIKI_BIN" "${DEPLOY_ARGS[@]}"

# A theme repository needs the network; a failed import leaves the built-in
# themes as they are, so it never fails the install.
for repo in "${THEME_REPOS[@]}"; do
    if [[ "$DRY_RUN" -eq 1 ]]; then
        printf '[dry-run] %s theme import %s\n' "$KAIKI_BIN" "$repo"
    elif ! "$KAIKI_BIN" theme import "$repo"; then
        echo "kaiki-install: could not import all of $repo; retry later with: kaiki theme import $repo" >&2
    fi
done

# update.sh reads this mark, so an update does not import what was declined here.
if [[ "$DRY_RUN" -eq 0 ]]; then
    skip_mark="${XDG_STATE_HOME:-$HOME/.local/state}/kaiki/skip-theme-repos"
    if [[ "$SKIP_THEME_REPOS" -eq 0 ]]; then
        rm -f "$skip_mark"
    elif ! { mkdir -p "${skip_mark%/*}" && : >"$skip_mark"; }; then
        echo "kaiki-install: could not write $skip_mark; the next update will import the base themes" >&2
    fi
fi

# Before hyprimate: its build takes minutes, and sudo would ask for the password again.
login_step "$KAIKI_BIN"
wine_step "$KAIKI_BIN"

# hyprimate is KaikiDE's signature animation engine (ADR-0003). It is built in user space,
# so a skipped or failed build only leaves native animations and never fails the install.
if want "$HYPRIMATE" "Build hyprimate physics animations? Downloads ~130 MB, uses ~720 MB, takes several minutes."; then
    if [[ "$DRY_RUN" -eq 1 ]]; then
        printf '[dry-run] %s anim build-hyprimate && %s anim apply --quiet\n' "$KAIKI_BIN" "$KAIKI_BIN"
    elif "$KAIKI_BIN" anim build-hyprimate; then
        "$KAIKI_BIN" anim apply --quiet || true
        if [[ -n "${HYPRLAND_INSTANCE_SIGNATURE:-}" ]]; then
            # Capture instead of piping into head: an early-closing reader would SIGPIPE kaiki
            # and, under pipefail, abort an install whose build already succeeded.
            status_out="$("$KAIKI_BIN" anim status 2>/dev/null || true)"
            engine_line="$(grep -m1 '^Engine:' <<<"$status_out" || true)"
            echo "kaiki-install: animations: ${engine_line:-status unavailable (see: kaiki anim status)}"
        else
            echo "kaiki-install: hyprimate built; physics animations activate at your next Hyprland login."
        fi
    else
        echo "kaiki-install: hyprimate build failed; native Hyprland animations stay active." >&2
        echo "kaiki-install: retry later with: kaiki anim build-hyprimate" >&2
    fi
else
    echo "kaiki-install: hyprimate skipped; build it any time with: kaiki anim build-hyprimate"
fi
