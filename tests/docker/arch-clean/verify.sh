#!/usr/bin/env bash
set -euo pipefail

SRC_COPY="/tmp/kaiki-src"
rm -rf "$SRC_COPY"
cp -a /src "$SRC_COPY"
trap 'rm -rf "$SRC_COPY" /tmp/case-a /tmp/case-b /tmp/case-c-src /tmp/case-c-dst /tmp/case-c-sample.kaiki-pack.tar.gz /tmp/case-h' EXIT

echo "==> [1/7] Building and installing kaiki-de via makepkg"
(
    "$SRC_COPY/scripts/source-tarball.sh" "$SRC_COPY/packaging"
    cd "$SRC_COPY/packaging"
    SRCDEST="$SRC_COPY/packaging" makepkg -si --noconfirm --needed
)

for required in \
    /usr/bin/kaiki \
    /usr/bin/kaikid \
    /etc/xdg/quickshell/kaiki/shell.qml \
    /etc/xdg/quickshell/kaiki/shaders/glitch.frag.qsb \
    /etc/xdg/quickshell/kaiki/shaders/burn.frag.qsb \
    /usr/share/sounds/kaiki-shrine/index.theme \
    /usr/share/sounds/kaiki-shrine/stereo/message-new-instant.wav \
    /usr/share/sounds/kaiki-shrine/stereo/screen-capture.wav \
    /usr/share/sddm/themes/kaiki/Main.qml \
    /usr/share/kaiki/sddm.conf \
    /usr/lib/systemd/user/kaikid.service \
    /usr/lib/systemd/user/kaiki-shell.service; do
    if [[ ! -e "$required" ]]; then
        echo "clean-arch: missing packaged file: $required" >&2
        exit 1
    fi
done

# The package just brought Quickshell and Qt, which the Ubuntu runner of the
# other CI job lacks: this is where CI checks the QML.
make --no-print-directory -C "$SRC_COPY" qml-lint QML_REQUIRE=1

ver_out="$(/usr/bin/kaiki version)"
# Step 1 builds the in-tree PKGBUILD as is, so the binary carries its pkgver;
# install.sh is what stamps a checkout's git version (scripts/version.sh).
want_ver="kaiki $(sed -n 's/^pkgver=//p' "$SRC_COPY/packaging/PKGBUILD")"
echo "Installed: $ver_out"
if [[ "$ver_out" != "$want_ver" ]]; then
    echo "clean-arch: unexpected kaiki version: $ver_out (want $want_ver)" >&2
    exit 1
fi

echo "==> [2/7] Refreshing font cache and verifying mandatory base fonts"
fc-cache -f
mono_match="$(fc-match "JetBrainsMono Nerd Font")"
cjk_match="$(fc-match "Noto Sans CJK JP")"
echo "fc-match mono: $mono_match"
echo "fc-match cjk:  $cjk_match"
grep -qi "JetBrainsMono" <<<"$mono_match"
grep -qi "Noto" <<<"$cjk_match"

echo "==> [3/7] Checking install.sh --dry-run --yes"
"$SRC_COPY/scripts/install.sh" --dry-run --yes >/dev/null

# With no list given, install.sh installs what ~/.config/kaiki/pkg_user.lst and
# pkg_aur.lst name (config packs record their packages there): repo names and
# groups through pacman, the rest through an AUR helper.
PKG_HOME="/tmp/pkg-lists"
mkdir -p "$PKG_HOME/.config/kaiki"
printf 'git # a repo package\nxorg\n' >"$PKG_HOME/.config/kaiki/pkg_user.lst"
printf 'kaiki-no-such-package\n' >"$PKG_HOME/.config/kaiki/pkg_aur.lst"
pkg_out="$(HOME="$PKG_HOME" XDG_CONFIG_HOME="$PKG_HOME/.config" "$SRC_COPY/scripts/install.sh" --dry-run --yes --only-packages 2>&1)"
echo "$pkg_out"
grep -qF '[dry-run] sudo pacman -S --needed --noconfirm git xorg' <<<"$pkg_out"
grep -qE '^\[dry-run\] (paru|yay) -S --needed --noconfirm kaiki-no-such-package$' <<<"$pkg_out"
if grep -q 'kaiki deploy' <<<"$pkg_out"; then
    echo "install.sh --only-packages went on to deploy" >&2
    exit 1
fi

echo "==> [4/7] Case A: clean Arch home deploy, interactive shell, fast UI, rollback"
CASE_A="/tmp/case-a"
mkdir -p "$CASE_A"
if [[ -f /etc/skel/.bashrc ]]; then
    cp /etc/skel/.bashrc "$CASE_A/.bashrc"
else
    : > "$CASE_A/.bashrc"
fi
orig_a_sha="$(sha256sum "$CASE_A/.bashrc" | awk '{print $1}')"

export HOME="$CASE_A"
export XDG_CONFIG_HOME="$CASE_A/.config"
export XDG_DATA_HOME="$CASE_A/.local/share"
export XDG_CACHE_HOME="$CASE_A/.cache"
export XDG_STATE_HOME="$CASE_A/.local/state"
export KAIKI_OMB_REPO="/opt/oh-my-bash-mirror"
export TERM="xterm-256color"
unset WAYLAND_DISPLAY HYPRLAND_INSTANCE_SIGNATURE

kaiki deploy apply --yes --with-shell --with-autostart --skip-systemd

test -f "$CASE_A/.oh-my-bash/oh-my-bash.sh"
grep -q '^# >>> kaiki shell >>>$' "$CASE_A/.bashrc"
grep -q '"base"' "$XDG_CONFIG_HOME/kaiki/generated/profile.json"
test -f "$XDG_CONFIG_HOME/waybar/theme.css"
test -f "$XDG_CONFIG_HOME/waybar/config.jsonc"
test -f "$XDG_CONFIG_HOME/hypr/hyprland.lua"
test -f "$XDG_CACHE_HOME/kaiki/animations.lua"
# The active theme is state: it lives in the state dir, never in the rebuildable cache.
test -f "$XDG_STATE_HOME/kaiki/state.json"
test ! -e "$XDG_CACHE_HOME/kaiki/state.json"

bash_a_out="$(bash -ic 'printf "OSH=%s STARSHIP=%s\n" "${OSH:-}" "${STARSHIP_SHELL:-}"' 2>/dev/null)"
echo "Case A interactive bash: $bash_a_out"
grep -q "OSH=$CASE_A/.oh-my-bash STARSHIP=bash" <<<"$bash_a_out"

set +o pipefail
(sleep 0.3; printf '\033[1;1R'; sleep 0.5; printf 'q'; sleep 0.5) 2>/dev/null | timeout 8 script -qec 'kaiki ui --mode=fast theme' /dev/null >/dev/null
rc=$?
set -o pipefail
if [[ "$rc" -ne 0 ]]; then
    echo "clean-arch: fast UI exited with status $rc" >&2
    exit "$rc"
fi

status_a="$(kaiki deploy --json status)"
grep -q '"configured": true' <<<"$status_a"

kaiki deploy rollback
restored_a_sha="$(sha256sum "$CASE_A/.bashrc" | awk '{print $1}')"
if [[ "$restored_a_sha" != "$orig_a_sha" ]]; then
    echo "clean-arch: Case A .bashrc mismatch after rollback" >&2
    exit 1
fi
if [[ -e "$CASE_A/.oh-my-bash" ]]; then
    echo "clean-arch: Case A cloned .oh-my-bash still exists after rollback" >&2
    exit 1
fi
if [[ -e "$XDG_CONFIG_HOME/kaiki/generated/profile.json" ]]; then
    echo "clean-arch: Case A profile.json still exists after rollback" >&2
    exit 1
fi
if [[ -e "$XDG_CONFIG_HOME/hypr/hyprland.lua" ]]; then
    echo "clean-arch: Case A hyprland.lua still exists after rollback" >&2
    exit 1
fi

echo "==> [5/7] Case B: pre-existing ~/.oh-my-bash + custom ~/.bashrc preservation"
CASE_B="/tmp/case-b"
mkdir -p "$CASE_B"
cp -a /opt/oh-my-bash-mirror "$CASE_B/.oh-my-bash"
echo "preserve-omb" > "$CASE_B/.oh-my-bash/user-sentinel.txt"

cat > "$CASE_B/.bashrc" <<'EOF'
case $- in
*i*) ;;
*) return ;;
esac
export OSH="$HOME/.oh-my-bash"
OSH_THEME="font"
plugins=(git)
source "$OSH/oh-my-bash.sh"
alias custom_ok='echo preserved'
if command -v starship >/dev/null 2>&1; then
    eval "$(starship init bash)"
fi
EOF
orig_b_sha="$(sha256sum "$CASE_B/.bashrc" | awk '{print $1}')"

export HOME="$CASE_B"
export XDG_CONFIG_HOME="$CASE_B/.config"
export XDG_DATA_HOME="$CASE_B/.local/share"
export XDG_CACHE_HOME="$CASE_B/.cache"
export XDG_STATE_HOME="$CASE_B/.local/state"

kaiki deploy apply --yes --with-shell --with-autostart --skip-systemd

test -f "$CASE_B/.oh-my-bash/user-sentinel.txt"
grep -q '^OSH_THEME="font"$' "$CASE_B/.bashrc"
grep -q "custom_ok" "$CASE_B/.bashrc"

bash_b_out="$(bash -ic 'custom_ok && printf "THEME=%s STARSHIP=%s\n" "${OSH_THEME:-}" "${STARSHIP_SHELL:-}"' 2>/dev/null)"
echo "Case B interactive bash: $bash_b_out"
grep -q 'preserved' <<<"$bash_b_out"
grep -q 'THEME=font STARSHIP=bash' <<<"$bash_b_out"

kaiki deploy rollback
restored_b_sha="$(sha256sum "$CASE_B/.bashrc" | awk '{print $1}')"
if [[ "$restored_b_sha" != "$orig_b_sha" ]]; then
    echo "clean-arch: Case B .bashrc mismatch after rollback" >&2
    exit 1
fi
if [[ ! -f "$CASE_B/.oh-my-bash/user-sentinel.txt" ]]; then
    echo "clean-arch: Case B user .oh-my-bash was removed on rollback" >&2
    exit 1
fi

echo "==> [6/7] Case C: modular DE pack export/apply (.kaiki-pack.tar.gz) + rollback + local.json isolation + 0.1 layout migration"
CASE_C_SRC="/tmp/case-c-src"
CASE_C_DST="/tmp/case-c-dst"
CASE_C_PACK="/tmp/case-c-sample.kaiki-pack.tar.gz"
rm -rf "$CASE_C_SRC" "$CASE_C_DST" "$CASE_C_PACK"
mkdir -p \
    "$CASE_C_SRC/.config/kaiki/themes" \
    "$CASE_C_SRC/.config/hypr" \
    "$CASE_C_SRC/.local/share/kaiki/wallpapers/casec" \
    "$CASE_C_DST/.config/kaiki"

cat > "$CASE_C_SRC/.config/kaiki/themes/casec.json" <<'EOF'
{"id":"casec"}
EOF
printf 'fakejpg\n' > "$CASE_C_SRC/.local/share/kaiki/wallpapers/casec/wall.jpg"
printf '%s\n' '-- pack user lua' > "$CASE_C_SRC/.config/hypr/user.lua"
# The source home still has the 0.1 layout (YAML settings, state in the cache):
# the first command moves it into the XDG layout, converting YAML to JSON.
printf 'targets: []\n' > "$CASE_C_SRC/.config/kaiki/targets.yaml"
mkdir -p "$CASE_C_SRC/.cache/kaiki"
printf '{"theme":"shiro"}\n' > "$CASE_C_SRC/.cache/kaiki/state.json"
printf 'fd\nripgrep\n' > "$CASE_C_SRC/.config/kaiki/pkg_user.lst"
printf 'monitors:\n  - source-only\n' > "$CASE_C_SRC/.config/kaiki/local.yaml"

cat > "$CASE_C_DST/.config/kaiki/local.yaml" <<'EOF'
monitors:
  - target-keep
EOF

HOME="$CASE_C_SRC" \
XDG_CONFIG_HOME="$CASE_C_SRC/.config" \
XDG_DATA_HOME="$CASE_C_SRC/.local/share" \
XDG_CACHE_HOME="$CASE_C_SRC/.cache" \
XDG_STATE_HOME="$CASE_C_SRC/.local/state" \
    kaiki pack --json export --name=casec "$CASE_C_PACK" >/dev/null
grep -q '"targets"' "$CASE_C_SRC/.config/kaiki/targets.json"
grep -q 'source-only' "$CASE_C_SRC/.config/kaiki/local.json"
grep -q 'shiro' "$CASE_C_SRC/.local/state/kaiki/state.json"
# The YAML settings are the user's own and stay; the cache copy is removed.
test -f "$CASE_C_SRC/.config/kaiki/targets.yaml"
test ! -e "$CASE_C_SRC/.cache/kaiki/state.json"
if tar -tzf "$CASE_C_PACK" | grep -Eq '(^|/)(local\.(json|yaml)|pack\.yaml)$'; then
    echo "clean-arch: Case C export carried local settings or a YAML manifest" >&2
    exit 1
fi

export HOME="$CASE_C_DST"
export XDG_CONFIG_HOME="$CASE_C_DST/.config"
export XDG_DATA_HOME="$CASE_C_DST/.local/share"
export XDG_CACHE_HOME="$CASE_C_DST/.cache"
export XDG_STATE_HOME="$CASE_C_DST/.local/state"

kaiki pack apply --dry-run "$CASE_C_PACK"
if [[ -e "$XDG_CONFIG_HOME/kaiki/themes/casec.json" ]]; then
    echo "clean-arch: Case C dry-run created pack files" >&2
    exit 1
fi

kaiki pack apply --yes "$CASE_C_PACK"
test -f "$XDG_CONFIG_HOME/kaiki/themes/casec.json"
test -f "$XDG_DATA_HOME/kaiki/wallpapers/casec/wall.jpg"
test -f "$XDG_CONFIG_HOME/hypr/user.lua"
test -f "$XDG_CONFIG_HOME/kaiki/targets.json"
test -f "$XDG_CONFIG_HOME/kaiki/pkg_user.lst"
grep -q 'target-keep' "$XDG_CONFIG_HOME/kaiki/local.json"
if grep -q 'source-only' "$XDG_CONFIG_HOME/kaiki/local.json"; then
    echo "clean-arch: Case C pack apply leaked source local.json" >&2
    exit 1
fi

kaiki deploy rollback
for gone in \
    "$XDG_CONFIG_HOME/kaiki/themes/casec.json" \
    "$XDG_DATA_HOME/kaiki/wallpapers/casec/wall.jpg" \
    "$XDG_CONFIG_HOME/hypr/user.lua" \
    "$XDG_CONFIG_HOME/kaiki/targets.json" \
    "$XDG_CONFIG_HOME/kaiki/pkg_user.lst"; do
    if [[ -e "$gone" ]]; then
        echo "clean-arch: Case C file survived rollback: $gone" >&2
        exit 1
    fi
done
grep -q 'target-keep' "$XDG_CONFIG_HOME/kaiki/local.json"

echo "==> [extra] Case F: default deploy leaves shell rc files untouched and refuses without consent"
CASE_F="/tmp/case-f"
rm -rf "$CASE_F"
mkdir -p "$CASE_F"
printf '# user bashrc\n' > "$CASE_F/.bashrc"
printf '# user bash_profile\n' > "$CASE_F/.bash_profile"
rc_sums_before="$(sha256sum "$CASE_F/.bashrc" "$CASE_F/.bash_profile")"
export HOME="$CASE_F"
export XDG_CONFIG_HOME="$CASE_F/.config"
export XDG_DATA_HOME="$CASE_F/.local/share"
export XDG_CACHE_HOME="$CASE_F/.cache"
export XDG_STATE_HOME="$CASE_F/.local/state"
if kaiki deploy apply --skip-systemd </dev/null; then
    echo "clean-arch: Case F deploy applied without --yes and without a terminal" >&2
    exit 1
fi
test ! -e "$XDG_CONFIG_HOME/hypr/hyprland.lua"
kaiki deploy apply --yes --skip-systemd
test -f "$XDG_CONFIG_HOME/hypr/hyprland.lua"
test ! -e "$CASE_F/.oh-my-bash"
if [[ "$(sha256sum "$CASE_F/.bashrc" "$CASE_F/.bash_profile")" != "$rc_sums_before" ]]; then
    echo "clean-arch: Case F default deploy changed shell rc files" >&2
    exit 1
fi

echo "==> [extra] Case H: rollback --all undoes an install that was updated and got a pack"
CASE_H="/tmp/case-h"
rm -rf "$CASE_H"
mkdir -p "$CASE_H"
printf '# user bashrc\n' > "$CASE_H/.bashrc"
printf 'export FROM_PROFILE=yes\n' > "$CASE_H/.profile"
export HOME="$CASE_H"
export XDG_CONFIG_HOME="$CASE_H/.config"
export XDG_DATA_HOME="$CASE_H/.local/share"
export XDG_CACHE_HOME="$CASE_H/.cache"
export XDG_STATE_HOME="$CASE_H/.local/state"
kaiki deploy apply --yes --with-shell --with-autostart --skip-systemd
[[ "$(bash --norc -c '. ~/.bash_profile; echo "$FROM_PROFILE"')" == yes ]]
bash -ic true 2>/dev/null
kaiki deploy apply --yes --skip-systemd
kaiki pack apply --yes "$CASE_C_PACK"
printf '# mine\n' >> "$XDG_CONFIG_HOME/kitty/kitty.conf"
if kaiki deploy rollback --all </dev/null; then
    echo "clean-arch: Case H undid everything without consent" >&2
    exit 1
fi
kaiki deploy rollback --all --dry-run
test -f "$XDG_CONFIG_HOME/hypr/hyprland.lua"
all_out="$(kaiki deploy rollback --all --yes)"
echo "$all_out"
grep -q "kept.*kitty/kitty.conf" <<<"$all_out"
test -f "$XDG_CONFIG_HOME/kitty/kitty.conf"
[[ "$(cat "$CASE_H/.bashrc")" == '# user bashrc' ]]
for gone in "$CASE_H/.bash_profile" "$CASE_H/.oh-my-bash" "$XDG_CONFIG_HOME/hypr/hyprland.lua" \
    "$XDG_CONFIG_HOME/hypr/user.lua" "$XDG_CONFIG_HOME/kaiki/generated" "$XDG_CONFIG_HOME/kaiki/themes/casec.json"; do
    if [[ -e "$gone" ]]; then
        echo "clean-arch: Case H survived rollback --all: $gone" >&2
        exit 1
    fi
done

echo "==> [extra] Case G: kaiki login refuses without SDDM, then sets it up and undoes it"
if login_out="$(kaiki login enable --dry-run 2>&1)" || ! grep -q 'pacman -S --needed sddm' <<<"$login_out"; then
    echo "clean-arch: Case G expected a refusal that names the sddm package, got: $login_out" >&2
    exit 1
fi
sudo pacman -S --noconfirm --needed sddm
if kaiki login enable </dev/null; then
    echo "clean-arch: Case G enabled the login screen without consent" >&2
    exit 1
fi
kaiki login enable --dry-run
test ! -e /etc/sddm.conf.d/kaiki.conf
kaiki login enable --yes
[[ "$(basename "$(readlink /etc/systemd/system/display-manager.service)")" == sddm.service ]]
grep -q '^Current=kaiki$' /etc/sddm.conf.d/kaiki.conf
grep -q 'theme (kage' /var/lib/kaiki/login/theme.conf
# shiro is not built in: a bundle of it from the checkout, so no network is needed.
SHIRO_BUNDLE="$(mktemp -d)/shiro"
mkdir -p "$SHIRO_BUNDLE/wallpapers"
cp "$SRC_COPY/configs/moved/themes/shiro.json" "$SHIRO_BUNDLE/theme.json"
cp "$SRC_COPY"/configs/wallpapers/kage/*.jpg "$SHIRO_BUNDLE/wallpapers/01-tohaku-pine-trees.jpg"
kaiki theme import "$SHIRO_BUNDLE"
kaiki theme switch shiro >/dev/null
# Through the packaged symlink and as the greeter's own user.
sudo -u sddm grep -q 'theme (shiro' /usr/share/sddm/themes/kaiki/theme.conf.user
sudo -u sddm test -r /var/lib/kaiki/login/background
# A QML error makes the greeter log it and show its embedded theme (qrc:/theme), so a Qt
# update that breaks the theme is caught here and not at someone's login.
greeter_log="$(QT_FORCE_STDERR_LOGGING=1 QT_QPA_PLATFORM=offscreen timeout 8 sddm-greeter-qt6 --test-mode --theme /usr/share/sddm/themes/kaiki 2>&1 || true)"
echo "$greeter_log" | tail -n 5
grep -q 'Loading file:///usr/share/sddm/themes/kaiki/Main.qml' <<<"$greeter_log"
if grep -E 'themes/kaiki/[A-Za-z]+\.qml:[0-9]+|qrc:/theme' <<<"$greeter_log"; then
    echo "clean-arch: Case G the SDDM theme has QML errors" >&2
    exit 1
fi
kaiki login disable --yes
for gone in /etc/systemd/system/display-manager.service /etc/sddm.conf.d/kaiki.conf /var/lib/kaiki/login; do
    if [[ -e "$gone" || -L "$gone" ]]; then
        echo "clean-arch: Case G left behind: $gone" >&2
        exit 1
    fi
done

# The hyprimate build downloads ~130 MB and compiles C++ for several minutes, so it is opt-in
# (KAIKI_DOCKER_HYPRIMATE=1) rather than part of every CI run.
if [[ "${KAIKI_DOCKER_HYPRIMATE:-0}" == "1" ]]; then
    echo "==> [extra] Case D: hyprimate user-space build with pinned commit and checksums"
    sudo pacman -S --noconfirm --needed cmake
    CASE_D="/tmp/case-d"
    rm -rf "$CASE_D"
    mkdir -p "$CASE_D"
    export HOME="$CASE_D"
    export XDG_CONFIG_HOME="$CASE_D/.config"
    export XDG_DATA_HOME="$CASE_D/.local/share"
    export XDG_CACHE_HOME="$CASE_D/.cache"
    export XDG_STATE_HOME="$CASE_D/.local/state"
    # Run the real installer wiring (flags, build, anim apply, no-session message), not just the builder.
    install_out="$("$SRC_COPY/scripts/install.sh" --skip-pkg --yes --skip-wine --with-hyprimate 2>&1)"
    echo "$install_out" | tail -n 5
    grep -q 'activate at your next Hyprland login' <<<"$install_out"
    test -f "$XDG_CACHE_HOME/kaiki/animations.lua"
    test -f "$XDG_DATA_HOME/kaiki/hyprimate/hyprimate.so"
    grep -q '"abi_hash"' "$XDG_DATA_HOME/kaiki/hyprimate/abi.json"
    git -C "$XDG_DATA_HOME/kaiki/hyprimate/src" rev-parse HEAD | grep -q '^183a8bf42e60930ecc4934f02ac0d29c6c47da44$'

    echo "==> [extra] Case E: a failed hyprimate build still completes the install"
    # Removing cmake makes the builder's prerequisite check fail, the cheapest real failure.
    sudo pacman -R --noconfirm cmake
    CASE_E="/tmp/case-e"
    rm -rf "$CASE_E"
    mkdir -p "$CASE_E"
    export HOME="$CASE_E"
    export XDG_CONFIG_HOME="$CASE_E/.config"
    export XDG_DATA_HOME="$CASE_E/.local/share"
    export XDG_CACHE_HOME="$CASE_E/.cache"
    export XDG_STATE_HOME="$CASE_E/.local/state"
    fail_out="$("$SRC_COPY/scripts/install.sh" --skip-pkg --yes --skip-wine --with-hyprimate 2>&1)"
    grep -q 'retry later with: kaiki anim build-hyprimate' <<<"$fail_out"
    test ! -e "$XDG_DATA_HOME/kaiki/hyprimate/hyprimate.so"
fi

# Wine downloads ~360 MB here, so it is opt-in too (KAIKI_DOCKER_WINE=1).
if [[ "${KAIKI_DOCKER_WINE:-0}" == "1" ]]; then
    echo "==> [extra] Case I: Wine by default, and a ~/.wine that was there before"
    CASE_I="/tmp/case-i"
    rm -rf "$CASE_I"
    mkdir -p "$CASE_I"
    export HOME="$CASE_I"
    export XDG_CONFIG_HOME="$CASE_I/.config"
    export XDG_DATA_HOME="$CASE_I/.local/share"
    export XDG_CACHE_HOME="$CASE_I/.cache"
    export XDG_STATE_HOME="$CASE_I/.local/state"
    not_installed() { if pacman -Qq "$1" 2>/dev/null; then echo "$1 got installed" >&2; exit 1; fi; }
    wine_install() { "$SRC_COPY/scripts/install.sh" --skip-pkg --yes --skip-hyprimate --skip-theme-repos 2>&1; }
    # The image is a few days older than the mirrors, which drop old packages.
    sudo pacman -Syu --noconfirm >/dev/null
    # No kernel here, like a machine with one that Arch does not build: Wine must
    # not bring one.
    skip_out="$(wine_install)"
    grep -q 'Wine skipped: your kernel' <<<"$skip_out"
    not_installed wine
    not_installed linux
    # A stand-in for Arch's kernel, so that the rest can run without one.
    mkdir -p "$CASE_I/ntsync"
    printf 'pkgname=fake-ntsync\npkgver=1\npkgrel=1\narch=(any)\nprovides=(NTSYNC-MODULE)\npackage() { :; }\n' >"$CASE_I/ntsync/PKGBUILD"
    (cd "$CASE_I/ntsync" && makepkg -si --noconfirm >/dev/null 2>&1)
    wine_install | tail -n 8
    not_installed linux
    kaiki wine status
    kaiki wine --json status | grep -q '"state": "ready"'
    kaiki wine --json status | grep -q '"driver": "wayland,x11"'
    # Without KaikiDE's mark it is a prefix of the user's.
    rm "$HOME/.wine/kaiki.json"
    wine_sum() { (cd "$HOME/.wine" && find . -type f -print0 | sort -z | xargs -0 sha256sum | sha256sum); }
    before="$(wine_sum)"
    wine_install >/dev/null
    test "$before" == "$(wine_sum)"
    kaiki wine --json status | grep -q '"state": "foreign"'
fi

if [[ "${KAIKI_DOCKER_HYPRIMATE:-0}" == "1" ]]; then
    echo "==> [7/7] clean-arch-docker: PASS (Cases A-C and F-H, plus hyprimate Cases D-E)"
else
    echo "==> [7/7] clean-arch-docker: PASS (Cases A-C and F-H verified)"
fi
