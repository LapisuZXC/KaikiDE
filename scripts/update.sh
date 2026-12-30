#!/usr/bin/env bash
# Updates KaikiDE from this checkout: pulls the new commits, rebuilds and
# reinstalls the package, redeploys and regenerates the active theme.
#
# It reuses install.sh, with the choices made at install time kept: the shell,
# login autostart, hyprimate and Wine steps are skipped, as is the import of
# theme repositories if it was declined (rerun install.sh to change them), and
# deploy still writes starter configs only where you have none.
set -euo pipefail

usage() {
    cat <<'EOF'
Usage: ./scripts/update.sh [options]

Pull the new commits of this checkout and reinstall KaikiDE from them.

Options:
  --check      Only say whether an update is available (exit 0: up to date, 10: update
               available, or an earlier one did not finish)
  --dry-run    Show the incoming commits and the planned steps; change nothing
  --yes        Do not ask for confirmation (passes --yes to install.sh)
  --rebuild    Reinstall even when there is nothing new
  -h, --help   Show this help
EOF
}

# The whole script is one function, called on the last line: bash reads a
# script as it runs, and the pull below may rewrite this very file.
main() {
    local check=0 dry_run=0 yes=0 rebuild=0
    while [[ $# -gt 0 ]]; do
        case "$1" in
            --check) check=1 ;;
            --dry-run | -n) dry_run=1 ;;
            --yes | -y) yes=1 ;;
            --rebuild) rebuild=1 ;;
            -h | --help) usage; return 0 ;;
            *) echo "update.sh: unknown option $1" >&2; usage >&2; return 2 ;;
        esac
        shift
    done

    local repo
    repo="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
    g() { git -C "$repo" "$@"; }

    if [[ "${EUID:-$(id -u)}" -eq 0 ]]; then
        echo "update.sh: run as a regular user (do not use sudo or root)." >&2
        return 1
    fi
    if ! g rev-parse --git-dir >/dev/null 2>&1; then
        echo "update.sh: $repo is not a git checkout; reinstall from a git clone." >&2
        return 1
    fi
    local branch upstream
    branch="$(g symbolic-ref --quiet --short HEAD || true)"
    upstream="$(g rev-parse --abbrev-ref --symbolic-full-name '@{u}' 2>/dev/null || true)"
    if [[ -z "$branch" || -z "$upstream" ]]; then
        echo "update.sh: the checkout is not on a branch that tracks a remote (git switch main)." >&2
        return 1
    fi

    # Never pull over local edits: they would be lost or block the merge halfway.
    g update-index -q --refresh >/dev/null 2>&1 || true
    if ! g diff-index --quiet HEAD --; then
        echo "update.sh: the checkout has uncommitted changes; commit or stash them first:" >&2
        g status --short --untracked-files=no >&2
        return 1
    fi

    g fetch --quiet --tags "${upstream%%/*}"
    local behind ahead old
    behind="$(g rev-list --count "HEAD..$upstream")"
    ahead="$(g rev-list --count "$upstream..HEAD")"
    old="$("$repo/scripts/version.sh" "$repo")"

    if [[ "$ahead" -gt 0 ]]; then
        echo "update.sh: $branch has $ahead local commit(s) not on $upstream; update it by hand (git pull --rebase)." >&2
        return 1
    fi
    # The checkout alone does not say what is installed: an earlier run can have
    # pulled and then failed to build, or the user declined a question. The marker
    # covers the steps after the package. Without the package (a make install
    # copy) there is no version to compare.
    local pending installed resume=0
    pending="$(g rev-parse --absolute-git-dir)/kaiki-update-pending"
    installed="$(pacman -Q kaiki-de 2>/dev/null || true)"
    installed="${installed#kaiki-de }"
    installed="${installed%-*}"
    if [[ -n "$installed" && "$(vercmp "$installed" "$old")" -lt 0 ]]; then
        resume=1
    elif [[ -e "$pending" ]]; then
        resume=1
    fi

    if [[ "$behind" -eq 0 && "$resume" -eq 1 ]]; then
        echo "KaikiDE $old is pulled, but its install is not finished (installed package: ${installed:-none})."
        if [[ "$check" -eq 1 ]]; then
            return 10
        fi
    elif [[ "$behind" -eq 0 ]]; then
        echo "KaikiDE $old is up to date ($upstream)."
        if [[ "$check" -eq 1 || "$rebuild" -eq 0 ]]; then
            return 0
        fi
    else
        echo "KaikiDE $old: $behind new commit(s) on $upstream:"
        g log --oneline --no-decorate "HEAD..$upstream" | head -n 30 | sed 's/^/  /'
        if [[ "$behind" -gt 30 ]]; then
            echo "  ..."
        fi
        if [[ "$check" -eq 1 ]]; then
            return 10
        fi
    fi

    # An update rebuilds KaikiDE; the extra packages of ~/.config/kaiki are
    # installed by install.sh on request (--only-packages), not on every update.
    local install_args=(--skip-shell --skip-autostart --skip-login --skip-hyprimate --skip-wine --skip-user-packages)
    if [[ -e "${XDG_STATE_HOME:-$HOME/.local/state}/kaiki/skip-theme-repos" ]]; then
        install_args+=(--skip-theme-repos)
    fi
    if [[ "$yes" -eq 1 ]]; then
        install_args+=(--yes)
    fi
    if [[ "$dry_run" -eq 1 ]]; then
        if [[ "$behind" -gt 0 ]]; then
            echo "[dry-run] git -C $repo merge --ff-only $upstream"
        fi
        echo "[dry-run] $repo/scripts/install.sh ${install_args[*]}"
        echo "[dry-run] kaiki theme switch   # regenerate the active theme"
        return 0
    fi
    if [[ "$yes" -eq 0 ]]; then
        local ans
        read -r -p "Update now? This rebuilds the package with sudo pacman. [Y/n] " ans
        if [[ "$ans" =~ ^[Nn] ]]; then
            echo "Nothing changed."
            return 0
        fi
    fi

    : >"$pending"
    if [[ "$behind" -gt 0 ]]; then
        g merge --quiet --ff-only "$upstream"
    fi
    # The pulled install.sh runs, so new install steps take effect at once.
    "$repo/scripts/install.sh" "${install_args[@]}"
    rm -f "$pending"

    local kaiki_bin
    kaiki_bin="$(command -v kaiki || true)"
    if [[ -n "$kaiki_bin" && "$kaiki_bin" != /usr/bin/kaiki ]]; then
        echo "update.sh: warning: $kaiki_bin comes before the updated /usr/bin/kaiki in PATH;" >&2
        echo "update.sh: remove it (a 'make install' copy) or it keeps running the old version." >&2
    fi
    # Templates may have changed: regenerate the active theme's files.
    # Only its "Kept your previous ..." lines matter here: where a config was saved.
    local switch_out
    if switch_out="$("${kaiki_bin:-/usr/bin/kaiki}" theme switch)"; then
        grep '^Kept your previous ' <<<"$switch_out" || true
    else
        echo "update.sh: theme regeneration failed; run: kaiki theme switch" >&2
    fi

    echo "KaikiDE updated: ${installed:-$old} -> $("$repo/scripts/version.sh" "$repo")"
}

main "$@"; exit $?
