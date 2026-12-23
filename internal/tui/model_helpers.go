package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func (m Model) handleModeShortcut(key string) (tea.Model, tea.Cmd) {
	switch m.mode {
	case ModeClip:
		return m.handleClipShortcut(key)
	case ModeCalendar:
		return m.handleCalendarShortcut(key)
	case ModePomodoro:
		return m.handlePomodoroKey(key)
	default:
		return m, nil
	}
}

func (m Model) handleClipShortcut(key string) (tea.Model, tea.Cmd) {
	rows := m.visibleListItems()
	if key == "W" {
		m.input = inputConfirm
		m.confirm = pendingConfirm{prompt: "Wipe clipboard history?", kind: "clip-wipe"}
		return m, nil
	}
	if (key == "d" || key == "x") && len(rows) > 0 && m.cursor < len(rows) && rows[m.cursor].clip != nil {
		raw := rows[m.cursor].clip.RawLine
		ctx, backend := m.ctx, m.backend
		return m, runCheckedAction(backend, "Deleted clip entry", true, func(b Backend) error {
			return b.ClipDelete(ctx, raw)
		})
	}
	return m, nil
}

func (m Model) handleCalendarShortcut(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "a":
		m.input = inputAddTask
		m.promptIn.SetValue("")
		m.promptIn.Placeholder = "Task or '09:00-10:00 Meeting' (RU/EN/JP)..."
		m.promptIn.EchoMode = textinput.EchoNormal
		return m, m.promptIn.Focus()
	case " ":
		return m.executeSelected()
	case "h", "left":
		m.calDay = m.calDay.AddDate(0, 0, -1)
		m.loadSeq++
		m.cursor = 0
		return m, m.loadModeCmd(ModeCalendar, m.loadSeq)
	case "l", "right":
		m.calDay = m.calDay.AddDate(0, 0, 1)
		m.loadSeq++
		m.cursor = 0
		return m, m.loadModeCmd(ModeCalendar, m.loadSeq)
	case "t":
		m.calDay = m.nowFn()
		m.loadSeq++
		m.cursor = 0
		return m, m.loadModeCmd(ModeCalendar, m.loadSeq)
	case "d", "x":
		return m.deleteSelectedCalendarTask()
	}
	return m, nil
}

func (m Model) deleteSelectedCalendarTask() (tea.Model, tea.Cmd) {
	rows := m.visibleListItems()
	if len(rows) == 0 || m.cursor >= len(rows) || rows[m.cursor].calItem == nil {
		return m, nil
	}
	ctx, backend, day, lineIdx := m.ctx, m.backend, m.formatCalDay(), rows[m.cursor].calItem.LineIdx
	return m, runCheckedAction(backend, "Deleted task", true, func(b Backend) error {
		return b.CalendarDelete(ctx, day, lineIdx)
	})
}

func (m Model) handlePomodoroKey(key string) (tea.Model, tea.Cmd) {
	ctx, backend := m.ctx, m.backend
	switch key {
	case " ", "space":
		return m, runPomodoroCmd(backend, "Pomodoro toggled", func(b Backend) (calendar.PomodoroState, error) {
			return b.PomodoroToggle(ctx)
		})
	case "r":
		return m, runPomodoroCmd(backend, "Pomodoro reset", func(b Backend) (calendar.PomodoroState, error) {
			return b.PomodoroReset(ctx)
		})
	case "s":
		return m, runPomodoroCmd(backend, "Phase skipped", func(b Backend) (calendar.PomodoroState, error) {
			return b.PomodoroSkip(ctx)
		})
	case "p":
		focusMin, breakMin := nextPomodoroPreset(m.pomo.FocusMin, m.pomo.BreakMin)
		label := fmt.Sprintf("Preset %d/%d min", focusMin, breakMin)
		return m, runPomodoroCmd(backend, label, func(b Backend) (calendar.PomodoroState, error) {
			return b.PomodoroSetPreset(ctx, focusMin, breakMin)
		})
	}
	return m, nil
}

func runPomodoroCmd(backend Backend, label string, fn func(Backend) (calendar.PomodoroState, error)) tea.Cmd {
	return func() tea.Msg {
		if backend == nil {
			return actionResultMsg{err: ErrNoBackend}
		}
		st, err := fn(backend)
		if err != nil {
			return actionResultMsg{err: err}
		}
		return actionResultMsg{status: label, pomo: &st}
	}
}

func nextPomodoroPreset(curFocus, curBreak int) (int, int) {
	switch {
	case curFocus == 25 && curBreak == 5:
		return 50, 10
	case curFocus == 50 && curBreak == 10:
		return 15, 3
	default:
		return 25, 5
	}
}

func splitTaskInput(raw string) (title, timeRange string) {
	fields := strings.Fields(raw)
	if len(fields) >= 2 && looksLikeTimeToken(fields[0]) {
		return strings.TrimSpace(strings.TrimPrefix(raw, fields[0])), fields[0]
	}
	return raw, ""
}

func looksLikeTimeToken(tok string) bool {
	if len(tok) == 5 {
		return isHHMM(tok)
	}
	if len(tok) == 11 && tok[5] == '-' {
		return isHHMM(tok[:5]) && isHHMM(tok[6:])
	}
	return false
}

func isHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	return isDigit(s[0]) && isDigit(s[1]) && isDigit(s[3]) && isDigit(s[4])
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func filterKeybindRows(entries []menu.KeybindEntry, q string) []listRow {
	rows := make([]listRow, 0, len(entries))
	for i := range entries {
		e := entries[i]
		if !matchesFilter(q, e.Keys, e.Action, e.Category, e.Command) {
			continue
		}
		rows = append(rows, listRow{
			id:      e.Keys,
			label:   fmt.Sprintf("%-18s %s", e.Keys, e.Action),
			desc:    e.Category,
			keybind: &e,
		})
	}
	return rows
}

func filterWiFiRows(state menu.WiFiState, q string) []listRow {
	toggleLabel := "Turn Wi-Fi On"
	if state.Enabled {
		toggleLabel = "Turn Wi-Fi Off"
	}
	rows := make([]listRow, 0, len(state.Networks)+1)
	if matchesFilter(q, toggleLabel, "toggle", "radio") {
		rows = append(rows, listRow{id: "wifi:toggle", label: toggleLabel, desc: "radio"})
	}
	for i := range state.Networks {
		n := state.Networks[i]
		if !matchesFilter(q, n.SSID, n.Security) {
			continue
		}
		desc := fmt.Sprintf("%d%% %s", n.Signal, n.Security)
		if n.Active {
			desc = "connected · " + desc
		} else if n.Saved {
			desc = "saved · " + desc
		}
		rows = append(rows, listRow{id: "ssid:" + n.SSID, label: n.SSID, desc: desc, active: n.Active, wifi: &n})
	}
	return rows
}

func filterPowerRows(actions []menu.PowerAction, q string) []listRow {
	rows := make([]listRow, 0, len(actions))
	for _, a := range actions {
		if !matchesFilter(q, a.ID, a.Label, a.Description) {
			continue
		}
		rows = append(rows, listRow{id: a.ID, label: a.Label, desc: a.Description, dangerous: a.RequiresConfirm})
	}
	return rows
}

func filterClipRows(entries []menu.ClipEntry, q string) []listRow {
	rows := make([]listRow, 0, len(entries)+1)
	for i := range entries {
		e := entries[i]
		label := e.Preview
		desc := "text"
		if e.IsImage {
			label = fmt.Sprintf("[image %s %s] %s", e.Format, e.Dims, e.Size)
			desc = "image"
		}
		if !matchesFilter(q, label, e.ID, desc) {
			continue
		}
		rows = append(rows, listRow{id: e.ID, label: label, desc: desc, clip: &e})
	}
	if len(entries) > 0 && matchesFilter(q, "wipe", "clear") {
		rows = append(rows, listRow{id: "clip:wipe", label: "Wipe clipboard history", desc: "clear all", dangerous: true})
	}
	return rows
}

func filterThemeRows(themes []theme.Summary, q string) []listRow {
	rows := make([]listRow, 0, len(themes))
	for _, t := range themes {
		if !matchesFilter(q, t.ID, t.Label, t.Short, t.Variant) {
			continue
		}
		prefix := "  "
		if t.Active {
			prefix = "● "
		}
		desc := t.Variant + " · " + t.ID
		if t.Error != "" {
			desc = "broken: " + t.Error
		}
		rows = append(rows, listRow{id: t.ID, label: prefix + t.Label, desc: desc, active: t.Active})
	}
	return rows
}

func filterCalendarRows(items []calendar.DayItem, q string) []listRow {
	rows := make([]listRow, 0, len(items))
	for i := range items {
		it := items[i]
		if !matchesFilter(q, it.Title, it.TimeStr, it.Kind) {
			continue
		}
		box := "[ ]"
		if it.Done {
			box = "[x]"
		}
		label := box + " " + it.Title
		if it.TimeStr != "" {
			label = fmt.Sprintf("%s %s %s", box, it.TimeStr, it.Title)
		}
		rows = append(rows, listRow{id: fmt.Sprintf("line:%d", it.LineIdx), label: label, desc: it.Kind, active: it.Done, calItem: &it})
	}
	return rows
}
