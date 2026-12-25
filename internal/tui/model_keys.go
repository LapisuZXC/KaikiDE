package tui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.input {
	case inputSearch:
		return m.handleSearchKey(msg)
	case inputConfirm:
		return m.handleConfirmKey(msg)
	case inputPassword:
		return m.handlePasswordKey(msg)
	case inputAddTask:
		return m.handleAddTaskKey(msg)
	default:
		return m.handleNormalKey(msg)
	}
}

func (m Model) handleNormalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if nextMode, ok := m.modeByShortcut(key); ok {
		return m.switchMode(nextMode)
	}
	if next, cmd, handled := m.handleGlobalNavKey(key); handled {
		return next, cmd
	}
	return m.handleModeShortcut(key)
}

func (m Model) handleGlobalNavKey(key string) (tea.Model, tea.Cmd, bool) {
	switch key {
	case "q":
		return m, tea.Quit, true
	case "esc":
		next, cmd := m.handleEscKey()
		return next, cmd, true
	case "tab":
		next, cmd := m.cycleMode(1)
		return next, cmd, true
	case "shift+tab":
		next, cmd := m.cycleMode(-1)
		return next, cmd, true
	case "j", "down":
		m.moveCursor(1)
		return m, nil, true
	case "k", "up":
		m.moveCursor(-1)
		return m, nil, true
	case "/", "ctrl+f":
		next, cmd := m.startSearch()
		return next, cmd, true
	case "r":
		next, cmd := m.handleReloadKey()
		return next, cmd, true
	case "enter":
		next, cmd := m.executeSelected()
		return next, cmd, true
	default:
		return m, nil, false
	}
}

func (m Model) handleEscKey() (tea.Model, tea.Cmd) {
	if m.search.Value() != "" {
		m.search.SetValue("")
		m.cursor = 0
		return m, nil
	}
	return m, tea.Quit
}

func (m Model) startSearch() (tea.Model, tea.Cmd) {
	if m.mode == ModePomodoro {
		return m, nil
	}
	m.input = inputSearch
	return m, m.search.Focus()
}

func (m Model) handleReloadKey() (tea.Model, tea.Cmd) {
	if m.mode == ModePomodoro {
		return m.handlePomodoroKey("r")
	}
	m.loadSeq++
	m.loading = true
	return m, m.loadModeCmd(m.mode, m.loadSeq)
}

func (m Model) switchMode(next Mode) (tea.Model, tea.Cmd) {
	if next == m.mode {
		return m, nil
	}
	m.mode = next
	m.loadSeq++
	m.cursor = 0
	m.errText = ""
	m.status = ""
	m.search.SetValue("")
	m.input = inputNone
	if next == ModePower {
		m.loading = false
		return m, nil
	}
	m.loading = true
	return m, m.loadModeCmd(next, m.loadSeq)
}

func (m Model) cycleMode(delta int) (tea.Model, tea.Cmd) {
	all := slices.DeleteFunc(Modes(), m.isHidden)
	idx := slices.Index(all, m.mode)
	if idx < 0 {
		idx = 0
	}
	next := all[(idx+delta+len(all))%len(all)]
	return m.switchMode(next)
}

func (m Model) isHidden(mode Mode) bool { return slices.Contains(m.hidden, mode) }

func (m Model) modeByShortcut(key string) (Mode, bool) {
	all := Modes()
	if len(key) == 1 && key[0] >= '1' && key[0] <= '7' {
		idx := int(key[0] - '1')
		if idx < len(all) && !m.isHidden(all[idx]) {
			return all[idx], true
		}
	}
	return "", false
}

func (m *Model) moveCursor(delta int) {
	items := m.visibleListItems()
	if len(items) == 0 {
		m.cursor = 0
		return
	}
	m.cursor = (m.cursor + delta + len(items)) % len(items)
}
