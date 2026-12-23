package deploy

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func kaikiShellBlock() string {
	return shellBeginMark + "\n" +
		`if [[ $- == *i* ]]; then
    # Neovim is KaikiDE's editor (ADR-0011). A terminal opened from a Hyprland
    # started without uwsm does not see environment.d, so the default is named
    # here too, and only when you named no editor: VISUAL wins over EDITOR, so
    # setting it next to an EDITOR of yours would override your choice.
    if [[ -z "${EDITOR:-}" && -z "${VISUAL:-}" ]] && command -v nvim >/dev/null 2>&1; then
        export EDITOR=nvim VISUAL=nvim
    fi
    if [[ -z "${OSH:-}" && -f "$HOME/.oh-my-bash/oh-my-bash.sh" ]]; then
        export OSH="$HOME/.oh-my-bash"
        : "${OSH_THEME:=font}"
        completions=(git ssh)
        aliases=(general)
        plugins=(git)
        # shellcheck disable=SC1091
        source "$OSH/oh-my-bash.sh"
    fi
    if command -v starship >/dev/null 2>&1 && [[ -z "${STARSHIP_SHELL:-}" ]]; then
        eval "$(starship init bash)"
    fi
    # Greet each new kitty window with fastfetch. The key is per kitty instance and
    # window, so a nested shell (tmux, bash in bash) stays quiet while a window
    # opened from this shell still gets its own greeting.
    if [[ -n "${KITTY_WINDOW_ID:-}" && "${KAIKI_FASTFETCH_SHOWN:-}" != "${KITTY_PID:-}:${KITTY_WINDOW_ID}" ]] && command -v fastfetch >/dev/null 2>&1; then
        export KAIKI_FASTFETCH_SHOWN="${KITTY_PID:-}:${KITTY_WINDOW_ID}"
        fastfetch
    fi
fi
` + shellEndMark
}

func kaikiUWSMBlock() string {
	return uwsmBeginMark + "\n" +
		`# A display manager (SDDM) also runs this file, for a session it starts itself;
# only a text login has the session type tty.
if [[ -z "${DISPLAY:-}" && -z "${WAYLAND_DISPLAY:-}" && "${XDG_VTNR:-}" == "1" && "${XDG_SESSION_TYPE:-tty}" == "tty" ]] && command -v uwsm >/dev/null 2>&1; then
    if uwsm check may-start; then
        exec systemd-cat -t uwsm_start uwsm start hyprland-uwsm.desktop
    fi
fi
` + uwsmEndMark
}

func hasFencedBlock(content string) bool {
	start := strings.Index(content, shellBeginMark)
	if start < 0 {
		return false
	}
	return strings.Contains(content[start:], shellEndMark)
}

func upsertFencedBlock(existing, beginMarker, endMarker, block string) string {
	start := strings.Index(existing, beginMarker)
	if start >= 0 {
		if relEnd := strings.Index(existing[start:], endMarker); relEnd >= 0 {
			end := start + relEnd + len(endMarker)
			return existing[:start] + block + existing[end:]
		}
	}
	var b strings.Builder
	b.WriteString(existing)
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		b.WriteByte('\n')
	}
	if strings.TrimSpace(existing) != "" {
		b.WriteByte('\n')
	}
	b.WriteString(block)
	b.WriteByte('\n')
	return b.String()
}

func ombEntryPath(homeDir string) string {
	return filepath.Join(homeDir, ".oh-my-bash", "oh-my-bash.sh")
}

func isOMBInstalled(homeDir string) bool {
	_, err := os.Stat(ombEntryPath(homeDir))
	return err == nil
}

func ensureOMB(
	ctx context.Context,
	homeDir, repoURL string,
	runner Runner,
	lookPath func(string) (string, error),
	dryRun bool,
) (cloned bool, status string, err error) {
	if isOMBInstalled(homeDir) {
		return false, "preserved", nil
	}
	if dryRun {
		return false, "dry-run", nil
	}
	if _, lpErr := lookPath("git"); lpErr != nil || runner == nil {
		return false, "failed", ErrMissingGit
	}
	ombDir := filepath.Join(homeDir, ".oh-my-bash")
	_, errOut, runErr := runner.Run(ctx, "git", "clone", "--depth=1", repoURL, ombDir)
	if runErr != nil {
		return false, "failed", fmt.Errorf("clone oh-my-bash: %s (%w)", strings.TrimSpace(errOut), runErr)
	}
	return true, "cloned", nil
}
