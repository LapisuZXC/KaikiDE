// Package tui implements KaikiDE's keyboard TUI on bubbletea, bubbles, and lipgloss (0% CGO).
// All Charmbracelet dependencies are isolated strictly inside this package.
package tui

import (
	"github.com/charmbracelet/lipgloss"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// Palette holds normalized hex colors of the active theme for TUI styling.
type Palette struct {
	BG0       string
	BG1       string
	BG2       string
	Border    string
	FG0       string
	FG1       string
	Muted     string
	Accent1   string
	Accent2   string
	Accent1FG string
	OK        string
	Warn      string
	Err       string
}

// DefaultPalette returns a high-contrast dark palette fallback when themes are unavailable.
func DefaultPalette() Palette {
	return Palette{
		BG0:       "#11131a",
		BG1:       "#191d28",
		BG2:       "#252b3b",
		Border:    "#394158",
		FG0:       "#eceff4",
		FG1:       "#c8d0e0",
		Muted:     "#7b849b",
		Accent1:   "#7aa2f7",
		Accent2:   "#bb9af7",
		Accent1FG: "#11131a",
		OK:        "#9ece6a",
		Warn:      "#e0af68",
		Err:       "#f7768e",
	}
}

// PaletteFromTheme converts a resolved KaikiDE theme into a TUI Palette.
func PaletteFromTheme(t theme.ResolvedTheme) Palette {
	def := DefaultPalette()
	c := t.Colors
	return Palette{
		BG0:       fallbackColor(c.BG0, def.BG0),
		BG1:       fallbackColor(c.BG1, def.BG1),
		BG2:       fallbackColor(c.BG2, def.BG2),
		Border:    fallbackColor(c.BorderIn, def.Border),
		FG0:       fallbackColor(c.FG0, def.FG0),
		FG1:       fallbackColor(c.FG1, def.FG1),
		Muted:     fallbackColor(c.Muted, def.Muted),
		Accent1:   fallbackColor(c.Accent1, def.Accent1),
		Accent2:   fallbackColor(c.Accent2, def.Accent2),
		Accent1FG: fallbackColor(c.Accent1FG, def.Accent1FG),
		OK:        fallbackColor(c.OK, def.OK),
		Warn:      fallbackColor(c.Warn, def.Warn),
		Err:       fallbackColor(c.Err, def.Err),
	}
}

func fallbackColor(val, def string) string {
	if val == "" {
		return def
	}
	return val
}

type uiStyles struct {
	frame      lipgloss.Style
	title      lipgloss.Style
	tabActive  lipgloss.Style
	tabIdle    lipgloss.Style
	itemNormal lipgloss.Style
	itemSel    lipgloss.Style
	itemDanger lipgloss.Style
	desc       lipgloss.Style
	muted      lipgloss.Style
	accent     lipgloss.Style
	ok         lipgloss.Style
	warn       lipgloss.Style
	err        lipgloss.Style
	promptBox  lipgloss.Style
	footer     lipgloss.Style
}

func buildStyles(p Palette) uiStyles {
	return uiStyles{
		frame: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Border)).
			Padding(0, 1),
		title: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Accent1)),
		tabActive: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Accent1FG)).
			Background(lipgloss.Color(p.Accent1)).
			Padding(0, 1),
		tabIdle: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.FG1)).
			Padding(0, 1),
		itemNormal: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.FG0)),
		itemSel: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Accent1FG)).
			Background(lipgloss.Color(p.Accent1)),
		itemDanger: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Err)),
		desc: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)),
		muted: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)),
		accent: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Accent2)),
		ok: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.OK)),
		warn: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Warn)),
		err: lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color(p.Err)),
		promptBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color(p.Accent1)).
			Padding(0, 1),
		footer: lipgloss.NewStyle().
			Foreground(lipgloss.Color(p.Muted)),
	}
}
