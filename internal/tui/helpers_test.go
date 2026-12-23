package tui_test

import (
	"context"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
	"github.com/LapisuZXC/KaikiDE/internal/tui"
)

type fakeBackend struct {
	mu         sync.Mutex
	curTheme   theme.ResolvedTheme
	themes     []theme.Summary
	switched   []string
	keybinds   []menu.KeybindEntry
	execBinds  []string
	wifi       menu.WiFiState
	wifiCalls  []string
	powerCalls []string
	clips      []menu.ClipEntry
	clipCalls  []string
	calByDay   map[string][]calendar.DayItem
	calCalls   []string
	calErr     error
	pomo       calendar.PomodoroState
	pomoCalls  []string
	eventsCh   <-chan protocol.Event
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{
		curTheme: theme.ResolvedTheme{
			ID:     "cyber",
			Colors: theme.Palette{Accent1: "#00f0ff", BG0: "#0a0e14", FG0: "#e6edf3"},
		},
		themes: []theme.Summary{
			{ID: "cyber", Label: "Cyber Night", Variant: "dark", Active: true},
			{ID: "sakura", Label: "Sakura Light", Variant: "light", Active: false},
		},
		keybinds: []menu.KeybindEntry{
			{Keys: "SUPER+T", Action: "Terminal / Терминал", Category: "apps", Command: "kitty"},
			{Keys: "SUPER+SHIFT+T", Action: "Theme switcher / Смена темы", Category: "configuration", Command: "kaiki tui theme"},
		},
		wifi: menu.WiFiState{
			Enabled:    true,
			ActiveSSID: "OfficeNet",
			Networks: []menu.WiFiNetwork{
				{SSID: "OfficeNet", Active: true, Signal: 82, Security: "WPA2", Secured: true, Saved: true},
				{SSID: "SavedHome", Signal: 70, Security: "WPA2", Secured: true, Saved: true},
				{SSID: "NewCafe", Signal: 60, Security: "WPA2", Secured: true, Saved: false},
			},
		},
		clips: []menu.ClipEntry{
			{ID: "10", Preview: "hello world", RawLine: "10\thello world"},
			{ID: "9", Preview: "[[ binary data 64 KiB png 800x600 ]]", RawLine: "9\t[[ binary data 64 KiB png 800x600 ]]", IsImage: true, Format: "png", Dims: "800x600", Size: "64 KiB"},
		},
		calByDay: map[string][]calendar.DayItem{
			"2026-12-11": {
				{LineIdx: 3, Title: "Write TUI tests", Kind: "task"},
				{LineIdx: 4, Title: "Review PR", TimeStr: "14:00-15:00", Kind: "event"},
			},
		},
		pomo: calendar.PomodoroState{
			Status:        "idle",
			Phase:         "focus",
			FocusMin:      25,
			BreakMin:      5,
			RemainingSec:  1500,
			SessionsToday: 2,
		},
	}
}

func (f *fakeBackend) CurrentTheme(_ context.Context) (theme.ResolvedTheme, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.curTheme, nil
}

func (f *fakeBackend) ListThemes(_ context.Context) ([]theme.Summary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]theme.Summary(nil), f.themes...), nil
}

func (f *fakeBackend) SwitchTheme(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.switched = append(f.switched, id)
	f.curTheme.ID = id
	f.curTheme.Colors.Accent1 = "#ff88aa"
	for i := range f.themes {
		f.themes[i].Active = f.themes[i].ID == id
	}
	return nil
}

func (f *fakeBackend) Keybinds(_ context.Context, _ string) ([]menu.KeybindEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]menu.KeybindEntry(nil), f.keybinds...), nil
}

func (f *fakeBackend) RunKeybind(_ context.Context, entry menu.KeybindEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.execBinds = append(f.execBinds, entry.Command)
	return nil
}

func (f *fakeBackend) WiFiStatus(_ context.Context) (menu.WiFiState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.wifi, nil
}

func (f *fakeBackend) ToggleWiFi(_ context.Context, enable bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wifi.Enabled = enable
	if enable {
		f.wifiCalls = append(f.wifiCalls, "toggle:on")
	} else {
		f.wifiCalls = append(f.wifiCalls, "toggle:off")
	}
	return nil
}

func (f *fakeBackend) ConnectWiFi(_ context.Context, ssid, password string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wifiCalls = append(f.wifiCalls, "connect:"+ssid+":"+password)
	return nil
}

func (f *fakeBackend) ConnectSavedWiFi(_ context.Context, ssid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wifiCalls = append(f.wifiCalls, "saved:"+ssid)
	return nil
}

func (f *fakeBackend) DisconnectWiFi(_ context.Context, ssid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wifiCalls = append(f.wifiCalls, "disconnect:"+ssid)
	return nil
}

func (f *fakeBackend) PowerActions() []menu.PowerAction {
	return menu.PowerActions()
}

func (f *fakeBackend) ExecutePower(_ context.Context, id string, confirmed bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if confirmed {
		f.powerCalls = append(f.powerCalls, id+":confirmed")
	} else {
		f.powerCalls = append(f.powerCalls, id)
	}
	return nil
}

func (f *fakeBackend) ClipList(_ context.Context) ([]menu.ClipEntry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]menu.ClipEntry(nil), f.clips...), nil
}

func (f *fakeBackend) ClipCopy(_ context.Context, rawLine string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clipCalls = append(f.clipCalls, "copy:"+rawLine)
	return nil
}

func (f *fakeBackend) ClipDelete(_ context.Context, rawLine string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clipCalls = append(f.clipCalls, "delete:"+rawLine)
	return nil
}

func (f *fakeBackend) ClipWipe(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clipCalls = append(f.clipCalls, "wipe")
	f.clips = nil
	return nil
}

func (f *fakeBackend) CalendarDay(_ context.Context, day string) ([]calendar.DayItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]calendar.DayItem(nil), f.calByDay[day]...), nil
}

func (f *fakeBackend) CalendarAdd(_ context.Context, day, title, timeRange string) (calendar.DayItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calCalls = append(f.calCalls, "add:"+day+":"+timeRange+":"+title)
	item := calendar.DayItem{LineIdx: 9, Title: title, TimeStr: timeRange, Kind: "task"}
	f.calByDay[day] = append(f.calByDay[day], item)
	return item, nil
}

func (f *fakeBackend) CalendarToggle(_ context.Context, day string, item calendar.DayItem) (calendar.DayItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calCalls = append(f.calCalls, "toggle:"+day)
	if f.calErr != nil {
		return calendar.DayItem{}, f.calErr
	}
	for i := range f.calByDay[day] {
		if f.calByDay[day][i].LineIdx == item.LineIdx {
			f.calByDay[day][i].Done = !f.calByDay[day][i].Done
			return f.calByDay[day][i], nil
		}
	}
	return calendar.DayItem{}, nil
}

func (f *fakeBackend) CalendarDelete(_ context.Context, day string, item calendar.DayItem) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calCalls = append(f.calCalls, strings.TrimSuffix("delete:"+day+":"+item.Line, ":"))
	return f.calErr
}

func (f *fakeBackend) PomodoroStatus(_ context.Context) (calendar.PomodoroState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pomo, nil
}

func (f *fakeBackend) PomodoroToggle(_ context.Context) (calendar.PomodoroState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pomoCalls = append(f.pomoCalls, "toggle")
	f.pomo.Status = "running"
	return f.pomo, nil
}

func (f *fakeBackend) PomodoroReset(_ context.Context) (calendar.PomodoroState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pomoCalls = append(f.pomoCalls, "reset")
	f.pomo.Status = "idle"
	return f.pomo, nil
}

func (f *fakeBackend) PomodoroSkip(_ context.Context) (calendar.PomodoroState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pomoCalls = append(f.pomoCalls, "skip")
	f.pomo.Phase = "break"
	return f.pomo, nil
}

func (f *fakeBackend) PomodoroSetPreset(_ context.Context, focusMin, breakMin int) (calendar.PomodoroState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pomoCalls = append(f.pomoCalls, "preset")
	f.pomo.FocusMin, f.pomo.BreakMin = focusMin, breakMin
	return f.pomo, nil
}

func (f *fakeBackend) Subscribe(_ context.Context) (<-chan protocol.Event, func(), error) {
	return f.eventsCh, func() {}, nil
}

func fixedNow() time.Time {
	return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
}

func keyMsg(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "space", " ":
		return tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func stepModel(m tui.Model, msg tea.Msg) tui.Model {
	next, cmd := m.Update(msg)
	out := next.(tui.Model)
	return runCmds(out, cmd)
}

func runCmds(m tui.Model, cmd tea.Cmd) tui.Model {
	if cmd == nil {
		return m
	}
	msg := cmd()
	if msg == nil {
		return m
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, sub := range batch {
			m = runCmds(m, sub)
		}
		return m
	}
	return stepModel(m, msg)
}

func typeRunes(m tui.Model, text string) tui.Model {
	for _, r := range text {
		// Drop returned textinput.Blink commands so unit tests do not sleep 530ms.
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(tui.Model)
	}
	return m
}

func pressNoCmd(m tui.Model, key string) tui.Model {
	next, _ := m.Update(keyMsg(key))
	return next.(tui.Model)
}
