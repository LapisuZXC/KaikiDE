package tui_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
	"github.com/LapisuZXC/KaikiDE/internal/tui"
)

func TestParseModeAndPalette(t *testing.T) {
	t.Parallel()

	m, err := tui.ParseMode("")
	if err != nil || string(m) != "keybinds" {
		t.Fatalf("ParseMode('') = (%q, %v), want keybinds", m, err)
	}
	if _, err := tui.ParseMode("nope"); !errors.Is(err, tui.ErrInvalidMode) {
		t.Errorf("ParseMode(nope) = %v, want ErrInvalidMode", err)
	}
	pal := tui.PaletteFromTheme(theme.ResolvedTheme{Colors: theme.Palette{Accent1: "#123456"}})
	if pal.Accent1 != "#123456" || pal.BG0 != "#11131a" {
		t.Errorf("PaletteFromTheme = %+v, want accent #123456 and fallback BG0", pal)
	}
}

func TestModelTabsKeybindsSearchAndExec(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeKeybinds, Backend: fb, Now: fixedNow})
	m = runCmds(m, m.Init())

	if !strings.Contains(m.View(), "SUPER+T") {
		t.Fatalf("initial view missing SUPER+T:\n%s", m.View())
	}
	m = pressNoCmd(m, "/")
	m = typeRunes(m, "смена темы")
	m = stepModel(m, keyMsg("enter"))

	if !slices.Equal(fb.execBinds, []string{"kaiki tui theme"}) {
		t.Errorf("execBinds = %v, want [kaiki tui theme]", fb.execBinds)
	}

	// Filter remains active after Enter: first Esc clears filter, second Esc quits TUI.
	next, cmd := m.Update(keyMsg("esc"))
	m = next.(tui.Model)
	if cmd != nil {
		t.Errorf("first Esc with active filter must clear filter without quitting")
	}
	if !strings.Contains(m.View(), "SUPER+T") {
		t.Errorf("after clearing filter SUPER+T must reappear:\n%s", m.View())
	}
	_, quitCmd := m.Update(keyMsg("esc"))
	if quitCmd == nil {
		t.Errorf("second Esc without active filter must return quit cmd")
	}

	m = stepModel(m, keyMsg("tab"))
	if string(m.Mode()) != "wifi" {
		t.Errorf("after Tab mode = %q, want wifi", m.Mode())
	}
	m = stepModel(m, keyMsg("7"))
	if string(m.Mode()) != "pomodoro" {
		t.Errorf("after '7' mode = %q, want pomodoro", m.Mode())
	}
}

func TestModelPowerConfirmationGuard(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModePower, Backend: fb, Now: fixedNow})
	m = runCmds(m, m.Init())

	// Index 4 = Reboot (requires confirmation).
	for range 4 {
		m = stepModel(m, keyMsg("j"))
	}
	m = stepModel(m, keyMsg("enter"))
	if !strings.Contains(m.View(), "Confirm Reboot?") {
		t.Fatalf("expected confirmation prompt, got:\n%s", m.View())
	}
	// Pressing Enter again must not confirm a destructive action.
	m = stepModel(m, keyMsg("enter"))
	if len(fb.powerCalls) != 0 {
		t.Fatalf("Enter must not confirm destructive power action: %v", fb.powerCalls)
	}
	m = stepModel(m, keyMsg("n"))
	if len(fb.powerCalls) != 0 || m.Status() != "Canceled" {
		t.Fatalf("n must cancel reboot: calls=%v status=%q", fb.powerCalls, m.Status())
	}

	m = stepModel(m, keyMsg("enter"))
	m = stepModel(m, keyMsg("y"))
	if m.Status() != "Executed: reboot" || !slices.Equal(fb.powerCalls, []string{"reboot:confirmed"}) {
		t.Errorf("after y: status=%q powerCalls=%v", m.Status(), fb.powerCalls)
	}
}

func TestModelDropsStaleOutOfOrderCalendarLoad(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	fb.calByDay["2026-12-12"] = []calendar.DayItem{{LineIdx: 1, Title: "Day-12 Task", Kind: "task"}}
	fb.calByDay["2026-12-13"] = []calendar.DayItem{{LineIdx: 2, Title: "Day-13 Task", Kind: "task"}}

	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeCalendar, Backend: fb, Now: fixedNow})
	// Capture a stale 2026-12-12 load command without executing it yet.
	next1, staleCmd := m.Update(keyMsg("l"))
	m = next1.(tui.Model)
	// Switch to 2026-12-13 and finish the fresh load first.
	m = stepModel(m, keyMsg("l"))
	if !strings.Contains(m.View(), "Day-13 Task") {
		t.Fatalf("expected Day-13 Task in view:\n%s", m.View())
	}
	// Deliver stale 2026-12-12 response; model must ignore it.
	staleMsg := staleCmd()
	m = stepModel(m, staleMsg)
	if !strings.Contains(m.View(), "Day-13 Task") || strings.Contains(m.View(), "Day-12 Task") {
		t.Errorf("stale calendar load overwrote active day view:\n%s", m.View())
	}
}

func TestModelCalendarActsOnTheRowShown(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	fb.calByDay["2026-12-11"] = []calendar.DayItem{{LineIdx: 1, Title: "Old task", Kind: "task", Line: "- [ ] Old task"}}
	fb.calErr = calendar.ErrNoteChanged
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeCalendar, Backend: fb, Now: fixedNow})
	m = runCmds(m, m.Init())

	// The next day is asked for but not loaded: the rows are still day 11's.
	next, _ := m.Update(keyMsg("l"))
	_, cmd := next.(tui.Model).Update(keyMsg("d"))
	_ = cmd()
	if !slices.Equal(fb.calCalls, []string{"delete:2026-12-11:- [ ] Old task"}) {
		t.Errorf("calCalls = %q, want the row's own day and line", fb.calCalls)
	}

	// A refusal reloads the rows and stays readable after the reload.
	fb.calByDay["2026-12-11"] = []calendar.DayItem{{LineIdx: 1, Title: "New task", Kind: "task", Line: "- [ ] New task"}}
	m = stepModel(m, keyMsg("d"))
	if !strings.Contains(m.View(), "New task") || strings.Contains(m.View(), "Old task") {
		t.Errorf("rows not reloaded after a refusal:\n%s", m.View())
	}
	if !strings.Contains(m.Status(), "the note changed since it was shown") {
		t.Errorf("Status = %q, want the refusal", m.Status())
	}
}

func TestModelNilBackendDoesNotPanic(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		mode tui.Mode
		keys []string
	}{
		{mode: tui.ModeWiFi, keys: []string{"enter"}},
		{mode: tui.ModeClip, keys: []string{"W", "y"}},
		{mode: tui.ModePomodoro, keys: []string{" ", "r", "s", "p"}},
	} {
		m := tui.NewModel(context.Background(), tui.Config{Mode: tc.mode, Now: fixedNow})
		for _, k := range tc.keys {
			m = stepModel(m, keyMsg(k))
		}
		if !strings.Contains(m.Status(), "backend not configured") {
			t.Errorf("mode %q with nil backend status = %q, want ErrNoBackend", tc.mode, m.Status())
		}
	}
	// Ensure tea.WindowSizeMsg updates frame bounds on a narrow terminal without panic.
	narrow := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeCalendar, Now: fixedNow})
	narrow = stepModel(narrow, tea.WindowSizeMsg{Width: 42, Height: 12})
	if narrow.View() == "" {
		t.Error("expected non-empty view on narrow terminal")
	}
}

func TestHiddenTabsAreSkippedAndTheOthersKeepTheirDigits(t *testing.T) {
	t.Parallel()
	m := tui.NewModel(context.Background(), tui.Config{
		Mode: tui.ModeClip, Backend: newFakeBackend(), Now: fixedNow, Hidden: []tui.Mode{tui.ModeTheme, tui.ModePomodoro},
	})
	view := m.View()
	if strings.Contains(view, "5:theme") || !strings.Contains(view, "6:calendar") {
		t.Errorf("tabs:\n%s", view)
	}
	same, _ := m.Update(keyMsg("5"))
	if strings.Contains(same.View(), "Theme") {
		t.Errorf("the digit of a hidden tab opened it:\n%s", same.View())
	}
	next, _ := m.Update(keyMsg("tab"))
	if !strings.Contains(next.View(), "Calendar ·") {
		t.Errorf("Tab from clip did not skip to the calendar:\n%s", next.View())
	}
}
