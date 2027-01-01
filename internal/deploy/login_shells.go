package deploy

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Shell is a shell KaikiDE can set up: editor, prompt and greeting.
type Shell string

// The shells --with-shell knows.
const (
	Bash Shell = "bash"
	Zsh  Shell = "zsh"
	Fish Shell = "fish"
)

// zshrcName is zsh's interactive startup file, in $ZDOTDIR or the home directory.
const zshrcName = ".zshrc"

// ParseShells reads a comma-separated list of shells, each kept once.
func ParseShells(list string) ([]Shell, error) {
	var shells []Shell
	for name := range strings.SplitSeq(list, ",") {
		shell := Shell(strings.ToLower(strings.TrimSpace(name)))
		switch shell {
		case Bash, Zsh, Fish:
			if !slices.Contains(shells, shell) {
				shells = append(shells, shell)
			}
		default:
			return nil, fmt.Errorf("%w %q: use bash, zsh or fish", ErrUnknownShell, name)
		}
	}
	return shells, nil
}

// LoginShell is the shell at path ($SHELL), or bash when it is none KaikiDE knows.
func LoginShell(path string) Shell {
	if shell := Shell(filepath.Base(path)); shell == Zsh || shell == Fish {
		return shell
	}
	return Bash
}

// zshBlock ends ~/.zshrc, so that it sees what the lines before it set up.
// zsh-syntax-highlighting must come last: it wraps the widgets that exist.
func zshBlock() string {
	return shellBeginMark + "\n" +
		`if [[ -o interactive ]]; then
    # Only when you named no editor: VISUAL wins over EDITOR, so setting it next
    # to an EDITOR of yours would override your choice.
    if [[ -z "${EDITOR:-}" && -z "${VISUAL:-}" ]] && (( ${+commands[nvim]} )); then
        export EDITOR=nvim VISUAL=nvim
    fi
    # -i: skip directories others can write to instead of asking at every start.
    if (( ! ${+functions[compdef]} )); then
        autoload -Uz compinit && compinit -i
    fi
    if (( ${+commands[starship]} && ! ${+functions[prompt_starship_precmd]} )); then
        eval "$(starship init zsh)"
    fi
    # Greet each new kitty window once; a nested shell stays quiet.
    if [[ -n "${KITTY_WINDOW_ID:-}" && "${KAIKI_FASTFETCH_SHOWN:-}" != "${KITTY_PID:-}:${KITTY_WINDOW_ID}" ]] && (( ${+commands[fastfetch]} )); then
        export KAIKI_FASTFETCH_SHOWN="${KITTY_PID:-}:${KITTY_WINDOW_ID}"
        fastfetch
    fi
    # Used when their Arch packages are installed and nothing loaded them yet.
    if (( ! ${+functions[_zsh_autosuggest_start]} )) && [[ -r /usr/share/zsh/plugins/zsh-autosuggestions/zsh-autosuggestions.zsh ]]; then
        source /usr/share/zsh/plugins/zsh-autosuggestions/zsh-autosuggestions.zsh
    fi
    if (( ! ${+functions[_zsh_highlight]} )) && [[ -r /usr/share/zsh/plugins/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh ]]; then
        source /usr/share/zsh/plugins/zsh-syntax-highlighting/zsh-syntax-highlighting.zsh
    fi
fi
` + shellEndMark
}

// zshrcCreated starts a ~/.zshrc that KaikiDE creates. zsh itself saves no
// history, and takes vi keys when the name of the editor has "vi" in it, as
// nvim does. It stands outside the block, so the user can change it.
const zshrcCreated = `# Created by kaiki deploy. These lines are yours to change; the block below is
# updated by kaiki deploy apply --with-shell=zsh.
HISTFILE="${ZDOTDIR:-$HOME}/.zsh_history"
HISTSIZE=10000
SAVEHIST=10000
setopt hist_ignore_dups inc_append_history
bindkey -e
`

// fishContent is a file of KaikiDE's own in conf.d, which fish reads before
// config.fish. The editor therefore waits for the first prompt: an EDITOR set in
// config.fish must not meet a VISUAL set here, which programs prefer.
const fishContent = editorEnvFirstLine + `: the prompt, the greeting and the editor (--with-shell=fish).
# Delete the first line to make this file yours. Settings of your own go into config.fish.
status is-interactive; or exit

function __kaiki_editor --on-event fish_prompt
    functions -e __kaiki_editor
    if test -z "$EDITOR" -a -z "$VISUAL"; and command -q nvim
        set -gx EDITOR nvim
        set -gx VISUAL nvim
    end
end

if command -q starship
    starship init fish | source
end

# Greet each new kitty window once; a nested shell stays quiet.
if set -q KITTY_WINDOW_ID; and command -q fastfetch
    set -q fish_greeting; or set -g fish_greeting
    if test "$KAIKI_FASTFETCH_SHOWN" != "$KITTY_PID:$KITTY_WINDOW_ID"
        set -gx KAIKI_FASTFETCH_SHOWN "$KITTY_PID:$KITTY_WINDOW_ID"
        fastfetch
    end
end
`

func (s *Service) fishPath() string {
	return filepath.Join(s.deps.ConfigDir, "fish", "conf.d", "kaiki.fish")
}

func (s *Service) zshrcFence() fence { return zshrcFenceIn(s.zdotdir()) }

func zshrcFenceIn(dir string) fence {
	return fence{path: filepath.Join(dir, zshrcName), begin: shellBeginMark, end: shellEndMark, created: zshrcCreated}
}

func (s *Service) zdotdir() string {
	if filepath.IsAbs(s.deps.ZDotDir) {
		return filepath.Clean(s.deps.ZDotDir)
	}
	return s.deps.HomeDir
}

// zshrcElsewhere reports that ~/.zshenv moves zsh's files while this process does
// not know where to: a block in ~/.zshrc would never be read.
func (s *Service) zshrcElsewhere() bool {
	if s.deps.ZDotDir != "" {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(s.deps.HomeDir, ".zshenv"))
	if err != nil {
		return false
	}
	for line := range strings.Lines(string(raw)) {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "#") && strings.Contains(line, "ZDOTDIR=") {
			return true
		}
	}
	return false
}

// shellPaths are the files the setup of the chosen shells writes.
func (s *Service) shellPaths(shells []Shell) []string {
	var paths []string
	for _, f := range s.shellFences(shells) {
		paths = append(paths, f.path)
	}
	if slices.Contains(shells, Fish) && editorEnvGenerated(s.fishPath()) {
		paths = append(paths, s.fishPath())
	}
	return paths
}

func (s *Service) shellFences(shells []Shell) []fence {
	var fences []fence
	if slices.Contains(shells, Bash) {
		fences = append(fences, s.bashrcFence())
	}
	if slices.Contains(shells, Zsh) && !s.zshrcElsewhere() {
		fences = append(fences, s.zshrcFence())
	}
	return fences
}

func (s *Service) applyZshrc(dryRun bool, rep *ApplyReport) error {
	f := s.zshrcFence()
	if s.zshrcElsewhere() {
		rep.Actions = append(rep.Actions, ActionResult{
			Name: "zshrc", Status: "skipped",
			Detail: "your ~/.zshenv sets ZDOTDIR; run this from zsh, or with ZDOTDIR=<that directory> in front",
		})
		return nil
	}
	content, exists, err := f.read()
	if err != nil {
		return err
	}
	if !exists {
		content = f.created
	}
	updated, err := f.upsert(content, zshBlock())
	if err != nil {
		return err
	}
	return s.writeShellFile("zshrc", f.path, updated, Zsh, dryRun, rep)
}

func (s *Service) applyFish(dryRun bool, rep *ApplyReport) error {
	path := s.fishPath()
	if !editorEnvGenerated(path) {
		rep.Actions = append(rep.Actions, ActionResult{Name: "fish", Status: "skipped", Path: path, Detail: "user-managed file preserved"})
		return nil
	}
	return s.writeShellFile("fish", path, fishContent, Fish, dryRun, rep)
}

func (s *Service) writeShellFile(name, path, content string, shell Shell, dryRun bool, rep *ApplyReport) error {
	err := writeOrDryRun(name, path, []byte(content), dryRun, rep)
	if err == nil {
		rep.Actions[len(rep.Actions)-1].Detail = s.shellHint(shell)
	}
	return err
}

// shellHint names the step KaikiDE leaves to the user: it installs no shell and
// does not change the login shell.
func (s *Service) shellHint(shell Shell) string {
	path, err := s.deps.LookPath(string(shell))
	switch {
	case err != nil:
		return fmt.Sprintf("%[1]s is not installed: sudo pacman -S %[1]s", shell)
	case s.deps.LoginShell != "" && filepath.Base(s.deps.LoginShell) != string(shell):
		return "not your login shell; to change that: chsh -s " + path
	}
	return ""
}
