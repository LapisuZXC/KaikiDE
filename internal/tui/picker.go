package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

// Picker implements menu.Picker over bubbletea (for `kaiki menu --picker=tui`).
type Picker struct {
	palette Palette
}

// NewPicker creates an interactive TUI picker using the active theme palette.
func NewPicker(p Palette) *Picker {
	return &Picker{palette: p}
}

// Pick opens an interactive filterable list in the terminal and returns the chosen item.
func (p *Picker) Pick(ctx context.Context, prompt string, items []menu.PickItem) (menu.PickItem, error) {
	if err := ctx.Err(); err != nil {
		return menu.PickItem{}, err
	}
	if len(items) == 0 {
		return menu.PickItem{}, menu.ErrCanceled
	}
	if err := requireInteractiveTTY(); err != nil {
		return menu.PickItem{}, err
	}
	m := NewPickModel(prompt, items, p.palette)
	finalModel, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen()).Run()
	if err != nil {
		return menu.PickItem{}, err
	}
	res, ok := finalModel.(PickModel)
	if !ok || res.Canceled() {
		return menu.PickItem{}, menu.ErrCanceled
	}
	return res.Selected(), nil
}

// Confirm prompts for explicit confirmation of a destructive action in the terminal.
func (p *Picker) Confirm(ctx context.Context, prompt string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if err := requireInteractiveTTY(); err != nil {
		return false, err
	}
	m := NewConfirmModel(prompt, p.palette)
	finalModel, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen()).Run()
	if err != nil {
		return false, err
	}
	res, ok := finalModel.(ConfirmModel)
	if !ok || res.Canceled() {
		return false, menu.ErrCanceled
	}
	return res.Confirmed(), nil
}

// PromptSecret prompts for secret input (Wi-Fi password) with character masking.
func (p *Picker) PromptSecret(ctx context.Context, prompt string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := requireInteractiveTTY(); err != nil {
		return "", err
	}
	m := NewSecretModel(prompt, p.palette)
	finalModel, err := tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen()).Run()
	if err != nil {
		return "", err
	}
	res, ok := finalModel.(SecretModel)
	if !ok || res.Canceled() || res.Value() == "" {
		return "", menu.ErrCanceled
	}
	return res.Value(), nil
}

// PickModel is a deterministic tea.Model for interactive list selection.
type PickModel struct {
	prompt    string
	all       []menu.PickItem
	filtered  []menu.PickItem
	cursor    int
	search    textinput.Model
	searching bool
	selected  menu.PickItem
	canceled  bool
	width     int
	height    int
	styles    uiStyles
}

// NewPickModel builds a list selection model with live UTF-8 filtering.
func NewPickModel(prompt string, items []menu.PickItem, p Palette) PickModel {
	ti := textinput.New()
	ti.Placeholder = "Type to filter (RU/EN/JP)..."
	ti.CharLimit = 128
	ti.Width = 48
	copied := append([]menu.PickItem(nil), items...)
	return PickModel{
		prompt:   prompt,
		all:      copied,
		filtered: copied,
		search:   ti,
		width:    80,
		height:   24,
		styles:   buildStyles(p),
	}
}

// Init implements tea.Model.
func (m PickModel) Init() tea.Cmd { return nil }

// Selected returns the item chosen by the user.
func (m PickModel) Selected() menu.PickItem { return m.selected }

// Canceled reports whether selection was canceled.
func (m PickModel) Canceled() bool { return m.canceled }

// Update handles key presses, terminal resizing, and textinput updates.
func (m PickModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	default:
		if m.searching {
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			return m, cmd
		}
	}
	return m, nil
}

func (m PickModel) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.canceled = true
		return m, tea.Quit
	case "esc":
		if m.searching {
			m.searching = false
			m.search.Blur()
			m.search.SetValue("")
			m.applyFilter()
			return m, nil
		}
		m.canceled = true
		return m, tea.Quit
	case "enter":
		if len(m.filtered) == 0 {
			m.canceled = true
			return m, tea.Quit
		}
		m.selected = m.filtered[m.cursor]
		return m, tea.Quit
	case "up", "ctrl+k", "ctrl+p":
		m.moveCursor(-1)
		return m, nil
	case "down", "ctrl+j", "ctrl+n":
		m.moveCursor(1)
		return m, nil
	}
	if m.searching {
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		m.applyFilter()
		return m, cmd
	}
	return m.handleNavKey(msg.String())
}

func (m PickModel) handleNavKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "k":
		m.moveCursor(-1)
	case "j":
		m.moveCursor(1)
	case "/", "ctrl+f":
		m.searching = true
		return m, m.search.Focus()
	case "q":
		m.canceled = true
		return m, tea.Quit
	}
	return m, nil
}

func (m *PickModel) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		m.cursor = 0
		return
	}
	m.cursor = (m.cursor + delta + len(m.filtered)) % len(m.filtered)
}

func (m *PickModel) applyFilter() {
	needle := strings.ToLower(strings.TrimSpace(m.search.Value()))
	if needle == "" {
		m.filtered = append([]menu.PickItem(nil), m.all...)
		m.cursor = clampIndex(m.cursor, len(m.filtered))
		return
	}
	out := make([]menu.PickItem, 0, len(m.all))
	for _, it := range m.all {
		if strings.Contains(strings.ToLower(it.Label), needle) ||
			strings.Contains(strings.ToLower(it.Description), needle) ||
			strings.Contains(strings.ToLower(it.Category), needle) {
			out = append(out, it)
		}
	}
	m.filtered = out
	m.cursor = clampIndex(m.cursor, len(m.filtered))
}

// View renders the selectable item list, filter input, and key hints.
func (m PickModel) View() string {
	var b strings.Builder
	b.WriteString(m.styles.title.Render(m.prompt))
	b.WriteByte('\n')
	if m.searching || m.search.Value() != "" {
		b.WriteString(m.styles.accent.Render("/ "))
		b.WriteString(m.search.View())
		b.WriteByte('\n')
	}
	start, end := visibleWindow(m.cursor, len(m.filtered), maxListRows(m.height, 6))
	lineLimit := max(innerFrameWidth(m.width)-2, 20)
	if len(m.filtered) == 0 {
		b.WriteString(m.styles.muted.Render("  No matching items"))
		b.WriteByte('\n')
	}
	for i := start; i < end; i++ {
		it := m.filtered[i]
		line := it.Label
		if it.Description != "" {
			line += "  —  " + it.Description
		}
		line = truncateRunes(line, lineLimit)
		if i == m.cursor {
			b.WriteString(m.styles.itemSel.Render("▸ " + line))
		} else if it.Dangerous {
			b.WriteString(m.styles.itemDanger.Render("  " + line))
		} else {
			b.WriteString(m.styles.itemNormal.Render("  " + line))
		}
		b.WriteByte('\n')
	}
	b.WriteString(m.styles.footer.Width(innerFrameWidth(m.width)).Render(
		fmt.Sprintf("%d/%d · j/k move · / search · enter select · esc cancel", len(m.filtered), len(m.all)),
	))
	return m.styles.frame.MaxWidth(max(m.width, 40)).Render(b.String())
}
