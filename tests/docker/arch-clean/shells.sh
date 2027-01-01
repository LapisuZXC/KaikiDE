#!/usr/bin/env bash
# Starts zsh and fish for real in the files `kaiki deploy apply --with-shell`
# writes. Needs kaiki, starship, zsh and fish on PATH; changes HOME only.
set -euo pipefail

fail() { echo "shells: $*" >&2; exit 1; }

base="$(mktemp -d)"
stubs="$base/bin"
mkdir -p "$stubs"
# Counts greetings; nvim only has to exist.
printf '#!/bin/sh\necho greeted >>"$GREETINGS"\n' >"$stubs/fastfetch"
printf '#!/bin/sh\n' >"$stubs/nvim"
chmod +x "$stubs"/*

export KAIKI_OMB_REPO="${KAIKI_OMB_REPO:-/opt/oh-my-bash-mirror}" TERM=xterm-256color
unset EDITOR VISUAL ZDOTDIR STARSHIP_SHELL WAYLAND_DISPLAY KITTY_PID KITTY_WINDOW_ID KAIKI_FASTFETCH_SHOWN

new_home() {
    export HOME="$base/$1" GREETINGS="$base/$1.greetings"
    export XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share" XDG_CACHE_HOME="$HOME/.cache" XDG_STATE_HOME="$HOME/.local/state"
    mkdir -p "$HOME"
    : >"$GREETINGS"
}

# session <shell> <lines>: types the lines into an interactive shell on a terminal
# of its own. Everything it shows goes to $HOME.log.
session() {
    { sleep 2; printf '%s\n' "$2"; sleep 1; printf 'exit\n'; sleep 1; } |
        env PATH="$stubs:$PATH" KITTY_PID=7 KITTY_WINDOW_ID=3 timeout 25 script -qec "$1 -i" /dev/null >"$HOME.log" 2>&1 || true
    if grep -aiE 'command not found|unknown command|parse error|no such file|compinit: insecure' "$HOME.log"; then
        fail "$1 complains at the start"
    fi
}

expect() { # <what> <want> <file>
    [[ "$(cat "$3" 2>/dev/null)" == "$2" ]] || { cat -v "$HOME.log" >&2; fail "$1: got '$(cat "$3" 2>/dev/null)', want '$2'"; }
}

deploy() { kaiki deploy apply --yes --skip-systemd "$@" >"$HOME.apply"; }

zsh_report='print -r -- "$EDITOR,$VISUAL,$STARSHIP_SHELL,${+functions[compdef]},${+functions[prompt_starship_precmd]},$SAVEHIST,${${(z)$(bindkey -lL main)}[3]}" >~/report; zsh -ic true'
fish_report='echo "$EDITOR,$VISUAL,$STARSHIP_SHELL,"(functions -q fish_right_prompt; echo $status) >~/report; fish -ic true'

new_home zsh-new
deploy --with-shell=zsh
session zsh "$zsh_report"
expect "zsh, no .zshrc before" "nvim,nvim,zsh,1,1,10000,emacs" "$HOME/report"
expect "zsh greets once per window, a nested one is quiet" "greeted" "$GREETINGS"
if [[ -r /usr/share/zsh/plugins/zsh-autosuggestions/zsh-autosuggestions.zsh ]]; then
    session zsh 'print -r -- "${+functions[_zsh_autosuggest_start]}${+functions[_zsh_highlight]}" >~/plugins'
    expect "zsh loads the plugins from Arch packages" "11" "$HOME/plugins"
fi
kaiki deploy rollback --all --yes >/dev/null
[[ ! -e "$HOME/.zshrc" ]] || fail "the .zshrc KaikiDE created outlived the rollback"

new_home zsh-own
printf 'export EDITOR=vim\nbindkey -v\nSAVEHIST=5' >"$HOME/.zshrc"
cp "$HOME/.zshrc" "$base/zshrc.before"
deploy --with-shell=zsh
session zsh "$zsh_report"
expect "zsh keeps the user's settings" "vim,,zsh,1,1,5,viins" "$HOME/report"
kaiki deploy rollback --all --yes >/dev/null
cmp "$HOME/.zshrc" "$base/zshrc.before" || fail ".zshrc is not what it was"

new_home fish-new
deploy --with-shell=fish
session fish "$fish_report"
expect "fish" "nvim,nvim,fish,0" "$HOME/report"
expect "fish greets once per window, a nested one is quiet" "greeted" "$GREETINGS"
! grep -a 'Welcome to fish' "$HOME.log" || fail "fish greets next to fastfetch"
fish -c true 2>&1 | grep . && fail "a fish script prints something"
kaiki deploy rollback --all --yes >/dev/null
[[ ! -e "$XDG_CONFIG_HOME/fish/conf.d/kaiki.fish" ]] || fail "kaiki.fish outlived the rollback"

new_home fish-own
mkdir -p "$XDG_CONFIG_HOME/fish"
printf 'set -gx EDITOR vim\n' >"$XDG_CONFIG_HOME/fish/config.fish"
deploy --with-shell=fish
session fish "$fish_report"
expect "fish keeps the editor of config.fish" "vim,,fish,0" "$HOME/report"

# Alone the flag means the login shell.
new_home login
SHELL=/usr/bin/fish deploy --with-shell --with-autostart
[[ -e "$XDG_CONFIG_HOME/fish/conf.d/kaiki.fish" && ! -e "$HOME/.bashrc" && ! -e "$HOME/.bash_profile" ]] || fail "--with-shell did not set up the login shell alone"
grep -q 'bash-profile.*login shell is fish' "$HOME.apply" || fail "the skipped autostart is not explained"

echo "shells: zsh and fish OK"
