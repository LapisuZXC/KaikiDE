package theme

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// fcitx5Theme is the name of the theme KaikiDE writes for the candidate window.
const fcitx5Theme = "kaiki"

type fcitx5Target struct{}

func (fcitx5Target) Name() string { return "fcitx5" }
func (fcitx5Target) Available(env targetEnv) bool {
	return env.deps.HomeDir != "" && env.deps.ConfigDir != "" && env.hasBin("fcitx5")
}

func (fcitx5Target) Apply(ctx context.Context, t ResolvedTheme, env targetEnv) error {
	dir := filepath.Join(env.deps.HomeDir, ".local", "share", "fcitx5", "themes", fcitx5Theme)
	for name, svg := range fcitx5Images(t) {
		if err := env.writeFile(filepath.Join(dir, name), []byte(svg)); err != nil {
			return err
		}
	}
	if err := renderAndWrite(env, "fcitx5-theme.conf.tmpl", filepath.Join(dir, "theme.conf"), newTemplateData(t, env)); err != nil {
		return err
	}
	if err := chooseFcitx5Theme(t, env, filepath.Join(env.deps.ConfigDir, "fcitx5", "conf", "classicui.conf")); err != nil {
		return err
	}
	if env.waylandLive && env.deps.Runner != nil && env.hasBin("busctl") {
		// It fails when fcitx5 is not running, which then reads the theme at its
		// start. Without auto-start=no the bus would start it.
		_, _, _ = env.deps.Runner.Run(ctx, "busctl", "--user", "--auto-start=no", "call", "org.fcitx.Fcitx5", "/controller",
			"org.fcitx.Fcitx.Controller1", "ReloadAddonConfig", "s", "classicui")
	}
	return nil
}

// fcitx5Images are the pictures theme.conf names. fcitx5 draws a plain color
// with square corners only; a picture with fixed corners gives the theme's radius.
func fcitx5Images(t ResolvedTheme) map[string]string {
	c := t.Colors
	// The frame of the shell's own menus (LangMenuCard.qml).
	frame := mixHex(c.BorderIn, c.Accent1, 0.35)
	// bg2 alone is hard to tell from bg1 in a one-color theme such as Kage.
	chosen := mixHex(c.BG2, c.Accent1, 0.18)
	return map[string]string{
		"panel.svg":     roundedSVG(2*(t.UI.Radius+t.UI.BorderWidth)+4, t.UI.Radius, t.UI.BorderWidth, c.BG1, frame),
		"highlight.svg": roundedSVG(fcitx5RowPicture, innerRadius(t.UI.Radius), 0, chosen, chosen),
		"prev.svg":      strokeSVG("M10 3 L5 8 L10 13", c.FG1),
		"next.svg":      strokeSVG("M6 3 L11 8 L6 13", c.FG1),
		"arrow.svg":     strokeSVG("M6 3 L11 8 L6 13", c.FG1),
		"radio.svg":     fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><circle cx="8" cy="8" r="3" fill=%q/></svg>`+"\n", c.Accent1),
	}
}

// innerRadius is the corner of a row inside a panel, as corner(6) in the shell.
func innerRadius(radius int) int { return min(radius, 6) }

// fcitx5RowPicture is the side of highlight.svg. It must be larger than the
// margins of a row in theme.conf (10+10), or fcitx5 has no middle to stretch and
// leaves a hole behind the word.
const fcitx5RowPicture = 32

// roundedSVG is a square picture of size pixels: a rounded rectangle with its
// border inside. fcitx5 keeps the corners and stretches what is between them.
func roundedSVG(size, radius, border int, fill, stroke string) string {
	inset := float64(border) / 2
	side := float64(size - border)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d"><rect x="%g" y="%g" width="%g" height="%g" rx="%g" fill=%q stroke=%q stroke-width="%d"/></svg>`+"\n",
		size, size, inset, inset, side, side, max(float64(radius)-inset, 0), fill, stroke, border)
}

func strokeSVG(path, color string) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16"><path d=%q fill="none" stroke=%q stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/></svg>`+"\n", path, color)
}

// chooseFcitx5Theme selects the theme in classicui.conf unless the user chose
// one of their own. Everything else in the file is theirs and stays. The font
// follows the theme only while nobody but KaikiDE has written the file:
// fcitx5-configtool saves every setting at once, so a font it saved may be a
// choice.
func chooseFcitx5Theme(t ResolvedTheme, env targetEnv, path string) error {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read %s: %w", path, err)
	}
	font := ""
	if err != nil || env.guard.Recorded(path) {
		font = fmt.Sprintf("%q", fmt.Sprintf("%s %d", t.Fonts.UI, t.Fonts.Size))
	}
	merged, changed := mergeFcitx5Choice(string(raw), font)
	if !changed {
		return nil
	}
	return env.guard.Carry(path, func() error { return writeFileAtomic(path, []byte(merged)) })
}

func mergeFcitx5Choice(existing, font string) (merged string, changed bool) {
	have := map[string]string{}
	docs := parseINISections(existing)
	if len(docs) == 0 || docs[0].name != "" {
		docs = append([]iniDocSection{{}}, docs...)
	}
	for _, line := range docs[0].lines {
		if key, val, ok := parseINILine(line); ok {
			have[key] = val
		}
	}
	var updates []iniKV
	// DarkTheme is used instead of Theme when fcitx5 follows the system's
	// dark mode; KaikiDE's theme is right in both.
	if isStockFcitx5Theme(have["Theme"]) {
		updates = append(updates, iniKV{"Theme", fcitx5Theme})
		if isStockFcitx5Theme(have["DarkTheme"]) {
			updates = append(updates, iniKV{"DarkTheme", fcitx5Theme})
		}
	}
	if font != "" {
		updates = append(updates, iniKV{"Font", font})
	}
	if len(updates) == 0 {
		return existing, false
	}
	docs[0].lines = applySectionKeys(docs[0].lines, updates)
	merged = joinINISections(docs)
	return merged, merged != existing
}

// isStockFcitx5Theme reports whether a value of classicui.conf is no choice of
// the user's: unset, what fcitx5-configtool writes by default, or KaikiDE's.
func isStockFcitx5Theme(name string) bool {
	switch name {
	case "", "default", "default-dark", fcitx5Theme:
		return true
	default:
		return false
	}
}
