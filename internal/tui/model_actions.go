package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

type listRow struct {
	id        string
	label     string
	desc      string
	dangerous bool
	active    bool
	keybind   *menu.KeybindEntry
	wifi      *menu.WiFiNetwork
	clip      *menu.ClipEntry
	calItem   *calendar.DayItem
}

func (m Model) loadModeCmd(mode Mode, seq int) tea.Cmd {
	ctx, backend, day := m.ctx, m.backend, m.formatCalDay()
	return func() tea.Msg {
		msg := modeLoadedMsg{seq: seq, mode: mode, calDay: day}
		if backend == nil {
			msg.err = ErrNoBackend
			return msg
		}
		switch mode {
		case ModeKeybinds:
			msg.keybinds, msg.err = backend.Keybinds(ctx, "")
		case ModeWiFi:
			msg.wifi, msg.err = backend.WiFiStatus(ctx)
		case ModePower:
			return msg
		case ModeClip:
			msg.clips, msg.err = backend.ClipList(ctx)
		case ModeTheme:
			msg.themes, msg.err = backend.ListThemes(ctx)
		case ModeCalendar:
			msg.calItems, msg.err = backend.CalendarDay(ctx, day)
		case ModePomodoro:
			msg.pomo, msg.err = backend.PomodoroStatus(ctx)
		}
		return msg
	}
}

func (m Model) visibleListItems() []listRow {
	q := m.search.Value()
	switch m.mode {
	case ModeKeybinds:
		return filterKeybindRows(m.keybinds, q)
	case ModeWiFi:
		return filterWiFiRows(m.wifi, q)
	case ModePower:
		return filterPowerRows(m.power, q)
	case ModeClip:
		return filterClipRows(m.clips, q)
	case ModeTheme:
		return filterThemeRows(m.themes, q)
	case ModeCalendar:
		return filterCalendarRows(m.calItems, q)
	default:
		return nil
	}
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.input = inputNone
		m.search.Blur()
		m.search.SetValue("")
		m.cursor = 0
		return m, nil
	case "enter":
		m.input = inputNone
		m.search.Blur()
		return m.executeSelected()
	case "up", "ctrl+k", "ctrl+p":
		m.moveCursor(-1)
		return m, nil
	case "down", "ctrl+j", "ctrl+n":
		m.moveCursor(1)
		return m, nil
	}
	var cmd tea.Cmd
	m.search, cmd = m.search.Update(msg)
	m.cursor = clampIndex(m.cursor, len(m.visibleListItems()))
	return m, cmd
}

func (m Model) handleConfirmKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		pending := m.confirm
		m.input = inputNone
		m.confirm = pendingConfirm{}
		return m, m.executeConfirmedCmd(pending)
	case "n", "N", "esc", "q":
		m.input = inputNone
		m.confirm = pendingConfirm{}
		m.status = "Canceled"
		return m, nil
	}
	return m, nil
}

func (m Model) handlePasswordKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.input = inputNone
		m.promptIn.Blur()
		m.promptIn.SetValue("")
		m.status = "Password entry canceled"
		return m, nil
	case "enter":
		pass := m.promptIn.Value()
		ssid := m.passSSID
		m.input = inputNone
		m.promptIn.Blur()
		m.promptIn.SetValue("")
		if pass == "" {
			m.status = "Empty password canceled"
			return m, nil
		}
		ctx, backend := m.ctx, m.backend
		return m, runCheckedAction(backend, "Connected to "+ssid, true, func(b Backend) error {
			return b.ConnectWiFi(ctx, ssid, pass)
		})
	}
	var cmd tea.Cmd
	m.promptIn, cmd = m.promptIn.Update(msg)
	return m, cmd
}

func (m Model) handleAddTaskKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.input = inputNone
		m.promptIn.Blur()
		m.promptIn.SetValue("")
		return m, nil
	case "enter":
		raw := strings.TrimSpace(m.promptIn.Value())
		m.input = inputNone
		m.promptIn.Blur()
		m.promptIn.SetValue("")
		if raw == "" {
			return m, nil
		}
		title, timeRange := splitTaskInput(raw)
		ctx, backend, day := m.ctx, m.backend, m.formatCalDay()
		return m, runCheckedAction(backend, "Added: "+title, true, func(b Backend) error {
			_, err := b.CalendarAdd(ctx, day, title, timeRange)
			return err
		})
	}
	var cmd tea.Cmd
	m.promptIn, cmd = m.promptIn.Update(msg)
	return m, cmd
}

func (m Model) executeSelected() (tea.Model, tea.Cmd) {
	if m.mode == ModePomodoro {
		return m.handlePomodoroKey("space")
	}
	rows := m.visibleListItems()
	if len(rows) == 0 || m.cursor >= len(rows) {
		return m, nil
	}
	row := rows[m.cursor]
	switch m.mode {
	case ModeKeybinds:
		return m.execKeybindRow(row)
	case ModeWiFi:
		return m.execWiFiRow(row)
	case ModePower:
		return m.execPowerRow(row)
	case ModeClip:
		return m.execClipRow(row)
	case ModeTheme:
		return m.execThemeRow(row)
	case ModeCalendar:
		return m.execCalendarToggleRow(row)
	default:
		return m, nil
	}
}

func (m Model) execKeybindRow(row listRow) (tea.Model, tea.Cmd) {
	if row.keybind == nil || strings.TrimSpace(row.keybind.Command) == "" {
		m.status = row.label
		return m, nil
	}
	entry := *row.keybind
	ctx, backend := m.ctx, m.backend
	return m, runCheckedAction(backend, "Executed: "+entry.Keys, false, func(b Backend) error {
		return b.RunKeybind(ctx, entry)
	})
}

func (m Model) execWiFiRow(row listRow) (tea.Model, tea.Cmd) {
	if row.id == "wifi:toggle" {
		return m, m.toggleWiFiCmd(!m.wifi.Enabled)
	}
	if row.wifi == nil {
		return m, nil
	}
	return m.execWiFiNetwork(*row.wifi)
}

func (m Model) toggleWiFiCmd(enable bool) tea.Cmd {
	ctx, backend := m.ctx, m.backend
	status := "Wi-Fi disabled"
	if enable {
		status = "Wi-Fi enabled"
	}
	return runCheckedAction(backend, status, true, func(b Backend) error {
		return b.ToggleWiFi(ctx, enable)
	})
}

func (m Model) execWiFiNetwork(net menu.WiFiNetwork) (tea.Model, tea.Cmd) {
	ctx, backend := m.ctx, m.backend
	if net.Active {
		return m, runCheckedAction(backend, "Disconnected from "+net.SSID, true, func(b Backend) error {
			return b.DisconnectWiFi(ctx, net.SSID)
		})
	}
	if net.Saved {
		return m, runCheckedAction(backend, "Connected to "+net.SSID, true, func(b Backend) error {
			return b.ConnectSavedWiFi(ctx, net.SSID)
		})
	}
	if net.Secured {
		return m.openPasswordPrompt(net.SSID)
	}
	return m, runCheckedAction(backend, "Connected to "+net.SSID, true, func(b Backend) error {
		return b.ConnectWiFi(ctx, net.SSID, "")
	})
}

func (m Model) openPasswordPrompt(ssid string) (tea.Model, tea.Cmd) {
	m.passSSID = ssid
	m.input = inputPassword
	m.promptIn.SetValue("")
	m.promptIn.Placeholder = "Password for " + ssid
	m.promptIn.EchoMode = textinput.EchoPassword
	m.promptIn.EchoCharacter = '•'
	return m, m.promptIn.Focus()
}

func runCheckedAction(backend Backend, status string, reload bool, fn func(Backend) error) tea.Cmd {
	return func() tea.Msg {
		if backend == nil {
			return actionResultMsg{err: ErrNoBackend}
		}
		if err := fn(backend); err != nil {
			return actionResultMsg{err: err}
		}
		return actionResultMsg{status: status, reload: reload}
	}
}

func (m Model) execPowerRow(row listRow) (tea.Model, tea.Cmd) {
	if row.id == menu.PowerCancel {
		return m, tea.Quit
	}
	if row.dangerous {
		m.input = inputConfirm
		m.confirm = pendingConfirm{
			prompt: fmt.Sprintf("Confirm %s?", row.label),
			kind:   "power",
			target: row.id,
		}
		return m, nil
	}
	ctx, backend, id := m.ctx, m.backend, row.id
	return m, runCheckedAction(backend, "Executed: "+id, false, func(b Backend) error {
		return b.ExecutePower(ctx, id, false)
	})
}

func (m Model) execClipRow(row listRow) (tea.Model, tea.Cmd) {
	if row.id == "clip:wipe" {
		m.input = inputConfirm
		m.confirm = pendingConfirm{prompt: "Wipe clipboard history?", kind: "clip-wipe"}
		return m, nil
	}
	if row.clip == nil {
		return m, nil
	}
	raw, id := row.clip.RawLine, row.id
	ctx, backend := m.ctx, m.backend
	return m, runCheckedAction(backend, "Copied entry #"+id, false, func(b Backend) error {
		return b.ClipCopy(ctx, raw)
	})
}

func (m Model) execThemeRow(row listRow) (tea.Model, tea.Cmd) {
	ctx, backend, id := m.ctx, m.backend, row.id
	return m, runCheckedAction(backend, "Theme switched: "+id, true, func(b Backend) error {
		return b.SwitchTheme(ctx, id)
	})
}

func (m Model) execCalendarToggleRow(row listRow) (tea.Model, tea.Cmd) {
	if row.calItem == nil {
		return m, nil
	}
	ctx, day, item := m.ctx, m.calItemsDay, *row.calItem
	return m, runSeenTaskAction(m.backend, "Updated task", func(b Backend) error {
		_, err := b.CalendarToggle(ctx, day, item)
		return err
	})
}

// runSeenTaskAction reloads the day after a refusal too: the usual reason for
// one is that the rows on screen are out of date.
func runSeenTaskAction(backend Backend, status string, fn func(Backend) error) tea.Cmd {
	return func() tea.Msg {
		if backend == nil {
			return actionResultMsg{err: ErrNoBackend}
		}
		return actionResultMsg{status: status, reload: true, err: fn(backend)}
	}
}

func (m Model) executeConfirmedCmd(p pendingConfirm) tea.Cmd {
	ctx, backend := m.ctx, m.backend
	switch p.kind {
	case "power":
		return runCheckedAction(backend, "Executed: "+p.target, false, func(b Backend) error {
			return b.ExecutePower(ctx, p.target, true)
		})
	case "clip-wipe":
		return runCheckedAction(backend, "Clipboard wiped", true, func(b Backend) error {
			return b.ClipWipe(ctx)
		})
	default:
		return nil
	}
}
