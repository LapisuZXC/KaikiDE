package menu

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// DMenuPicker implements Picker on top of native Wayland dmenu launchers (fuzzel, rofi, wofi).
type DMenuPicker struct {
	runner    CommandRunner
	backend   string
	rofiTheme string
}

// NewDMenuPicker creates a Picker adapter for the given backend ("auto", "dmenu", "fuzzel", "rofi", "wofi").
func NewDMenuPicker(runner CommandRunner, backend string) *DMenuPicker {
	return &DMenuPicker{
		runner:  runner,
		backend: strings.ToLower(strings.TrimSpace(backend)),
	}
}

// WithRofiTheme configures an explicit rofi theme file (e.g. ~/.config/rofi/dmenu.rasi) passed via -theme.
func (p *DMenuPicker) WithRofiTheme(path string) *DMenuPicker {
	p.rofiTheme = strings.TrimSpace(path)
	return p
}

// Pick renders items in an external dmenu launcher and returns the selected PickItem.
func (p *DMenuPicker) Pick(ctx context.Context, prompt string, items []PickItem) (PickItem, error) {
	if len(items) == 0 {
		return PickItem{}, ErrCanceled
	}
	bin, err := p.resolveBackend()
	if err != nil {
		return PickItem{}, err
	}
	lines := formatPickLines(items)
	stdin := []byte(strings.Join(lines, "\n") + "\n")
	args := dmenuPickArgs(bin, prompt, p.rofiTheme)
	out, stderr, runErr := p.runner.Run(ctx, stdin, bin, args...)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return PickItem{}, ctxErr
	}
	trimmed := strings.TrimSpace(string(out))
	if runErr != nil {
		if trimmed == "" && strings.TrimSpace(string(stderr)) == "" {
			return PickItem{}, ErrCanceled
		}
		return PickItem{}, formatCommandErr(bin, stderr, runErr)
	}
	if trimmed == "" {
		return PickItem{}, ErrCanceled
	}
	return matchPickedItem(bin, trimmed, lines, items)
}

// Confirm requests explicit No/Yes confirmation through the dmenu launcher.
func (p *DMenuPicker) Confirm(ctx context.Context, prompt string) (bool, error) {
	items := []PickItem{
		{ID: "no", Label: "No", Description: "Cancel action"},
		{ID: "yes", Label: "Yes", Description: "Proceed"},
	}
	picked, err := p.Pick(ctx, prompt, items)
	if err != nil {
		return false, err
	}
	return picked.ID == "yes", nil
}

// PromptSecret reads sensitive input (such as a Wi-Fi password) in masked dmenu mode.
func (p *DMenuPicker) PromptSecret(ctx context.Context, prompt string) (string, error) {
	bin, err := p.resolveBackend()
	if err != nil {
		return "", err
	}
	args := dmenuPasswordArgs(bin, prompt, p.rofiTheme)
	out, stderr, runErr := p.runner.Run(ctx, nil, bin, args...)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}
	secret := strings.TrimRight(string(out), "\r\n")
	if runErr != nil {
		if secret == "" && strings.TrimSpace(string(stderr)) == "" {
			return "", ErrCanceled
		}
		return "", formatCommandErr(bin, stderr, runErr)
	}
	if secret == "" {
		return "", ErrCanceled
	}
	return secret, nil
}

func (p *DMenuPicker) resolveBackend() (string, error) {
	if p.runner == nil {
		return "", fmt.Errorf("%w: command runner not configured", ErrUnavailable)
	}
	switch p.backend {
	case "", "auto", "dmenu":
		for _, candidate := range []string{"fuzzel", "rofi", "wofi"} {
			if _, err := p.runner.LookPath(candidate); err == nil {
				return candidate, nil
			}
		}
		return "", fmt.Errorf("%w: no dmenu backend found (tried fuzzel, rofi, wofi)", ErrUnavailable)
	case "fuzzel", "rofi", "wofi":
		if _, err := p.runner.LookPath(p.backend); err != nil {
			return "", fmt.Errorf("%w: %s not found in PATH", ErrUnavailable, p.backend)
		}
		return p.backend, nil
	default:
		return "", fmt.Errorf("%w: unsupported picker backend %q", ErrInvalidAction, p.backend)
	}
}

func dmenuPickArgs(bin, prompt, rofiTheme string) []string {
	switch bin {
	case "fuzzel":
		return []string{"--dmenu", "--index", "--prompt", prompt + ": "}
	case "rofi":
		args := []string{"-dmenu", "-i", "-format", "i", "-p", prompt}
		if rofiTheme != "" {
			args = append(args, "-theme", rofiTheme)
		}
		return args
	default:
		return []string{"--dmenu", "--insensitive", "--prompt", prompt}
	}
}

func dmenuPasswordArgs(bin, prompt, rofiTheme string) []string {
	switch bin {
	case "fuzzel":
		return []string{"--dmenu", "--password", "--lines", "0", "--prompt", prompt + ": "}
	case "rofi":
		args := []string{"-dmenu", "-password", "-l", "0", "-p", prompt}
		if rofiTheme != "" {
			args = append(args, "-theme", rofiTheme)
		}
		return args
	default:
		return []string{"--dmenu", "--password", "--prompt", prompt}
	}
}

func formatPickLines(items []PickItem) []string {
	lines := make([]string, len(items))
	for i, item := range items {
		label := sanitizePickField(item.Label)
		desc := sanitizePickField(item.Description)
		if desc == "" {
			lines[i] = label
		} else {
			lines[i] = label + "  —  " + desc
		}
	}
	return lines
}

func sanitizePickField(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

func matchPickedItem(bin, output string, lines []string, items []PickItem) (PickItem, error) {
	if bin == "fuzzel" || bin == "rofi" {
		idx, err := strconv.Atoi(output)
		if err != nil || idx < 0 || idx >= len(items) {
			return PickItem{}, fmt.Errorf("%w: unexpected %s index %q", ErrInvalidEntry, bin, output)
		}
		return items[idx], nil
	}
	for i, line := range lines {
		if line == output {
			return items[i], nil
		}
	}
	return PickItem{}, fmt.Errorf("%w: unrecognized selection %q", ErrInvalidEntry, output)
}
