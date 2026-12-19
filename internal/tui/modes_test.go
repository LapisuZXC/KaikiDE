package tui_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/tui"
)

func TestModelWiFiToggleSavedAndPassword(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeWiFi, Backend: fb, Now: fixedNow})
	m = runCmds(m, m.Init())

	// 0: toggle, 1: OfficeNet (active), 2: SavedHome (saved), 3: NewCafe (new secured).
	m = stepModel(m, keyMsg("j"))
	m = stepModel(m, keyMsg("enter")) // disconnect OfficeNet
	m = stepModel(m, keyMsg("j"))
	m = stepModel(m, keyMsg("enter")) // connect saved SavedHome
	m = stepModel(m, keyMsg("j"))
	m = pressNoCmd(m, "enter") // prompt password for NewCafe (Focus returns blink cmd)
	if !strings.Contains(m.View(), "Enter password") {
		t.Fatalf("expected password prompt, got:\n%s", m.View())
	}
	m = typeRunes(m, "latte123")
	m = stepModel(m, keyMsg("enter"))

	if m.Status() != "Connected to NewCafe" {
		t.Errorf("status = %q, want Connected to NewCafe", m.Status())
	}
	want := []string{"disconnect:OfficeNet", "saved:SavedHome", "connect:NewCafe:latte123"}
	if !slices.Equal(fb.wifiCalls, want) {
		t.Errorf("wifiCalls = %v, want %v", fb.wifiCalls, want)
	}
}

func TestModelClipCopyDeleteAndWipe(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeClip, Backend: fb, Now: fixedNow})
	m = runCmds(m, m.Init())

	m = stepModel(m, keyMsg("enter")) // copy entry 10
	m = stepModel(m, keyMsg("d"))     // delete entry 10
	m = stepModel(m, keyMsg("W"))     // prompt wipe confirmation
	m = stepModel(m, keyMsg("y"))     // confirm wipe

	if m.Status() != "Clipboard wiped" {
		t.Errorf("status = %q, want Clipboard wiped", m.Status())
	}
	want := []string{"copy:10\thello world", "delete:10\thello world", "wipe"}
	if !slices.Equal(fb.clipCalls, want) {
		t.Errorf("clipCalls = %v, want %v", fb.clipCalls, want)
	}
}

func TestModelThemeSwitchAndLiveEvents(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	evCh := make(chan protocol.Event, 2)
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeTheme, Backend: fb, Now: fixedNow}).WithEvents(evCh)

	// Trigger theme load directly without blocking on empty evCh.
	m = stepModel(m, keyMsg("r"))
	m = stepModel(m, keyMsg("j"))
	m = stepModel(m, keyMsg("enter"))
	if !slices.Equal(fb.switched, []string{"sakura"}) {
		t.Fatalf("switched = %v, want [sakura]", fb.switched)
	}
	if m.Palette().Accent1 != "#ff88aa" {
		t.Errorf("palette Accent1 = %q, want #ff88aa after theme switch", m.Palette().Accent1)
	}

	// Deliver TopicTheme live event and close channel.
	fb.mu.Lock()
	fb.curTheme.Colors.Accent1 = "#22cc88"
	fb.mu.Unlock()
	evCh <- protocol.Event{Topic: protocol.TopicTheme, Type: "switched"}
	close(evCh)

	m = runCmds(m, m.Init())
	if m.Palette().Accent1 != "#22cc88" {
		t.Errorf("palette Accent1 after live event = %q, want #22cc88", m.Palette().Accent1)
	}
}

func TestModelCalendarCRUDAndDayNav(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModeCalendar, Backend: fb, Now: fixedNow})
	m = runCmds(m, m.Init())

	if !strings.Contains(m.View(), "2026-12-11") || !strings.Contains(m.View(), "Write TUI tests") {
		t.Fatalf("calendar view missing items:\n%s", m.View())
	}
	m = stepModel(m, keyMsg(" ")) // toggle first task
	m = pressNoCmd(m, "a")        // add task with time block and Cyrillic text
	m = typeRunes(m, "09:30-10:30 Деплой")
	m = stepModel(m, keyMsg("enter"))
	m = stepModel(m, keyMsg("d")) // delete selected task
	m = stepModel(m, keyMsg("l")) // jump to next day
	if !strings.Contains(m.View(), "2026-12-12") {
		t.Errorf("expected next day 2026-12-12 in view:\n%s", m.View())
	}

	want := []string{"toggle:2026-12-11", "add:2026-12-11:09:30-10:30:Деплой", "delete:2026-12-11"}
	if !slices.Equal(fb.calCalls, want) {
		t.Errorf("calCalls = %v, want %v", fb.calCalls, want)
	}
}

func TestModelPomodoroControls(t *testing.T) {
	t.Parallel()

	fb := newFakeBackend()
	m := tui.NewModel(context.Background(), tui.Config{Mode: tui.ModePomodoro, Backend: fb, Now: fixedNow})
	m = runCmds(m, m.Init())

	if !strings.Contains(m.View(), "25:00") || !strings.Contains(m.View(), "Sessions today: 2") {
		t.Fatalf("pomodoro view = %s", m.View())
	}
	m = stepModel(m, keyMsg(" "))
	m = stepModel(m, keyMsg("s"))
	m = stepModel(m, keyMsg("p"))
	m = stepModel(m, keyMsg("r"))
	if m.Status() != "Pomodoro reset" {
		t.Errorf("status = %q, want Pomodoro reset", m.Status())
	}

	want := []string{"toggle", "skip", "preset", "reset"}
	if !slices.Equal(fb.pomoCalls, want) {
		t.Errorf("pomoCalls = %v, want %v", fb.pomoCalls, want)
	}
	if fb.pomo.FocusMin != 50 || fb.pomo.BreakMin != 10 {
		t.Errorf("preset = %d/%d, want 50/10", fb.pomo.FocusMin, fb.pomo.BreakMin)
	}
}
