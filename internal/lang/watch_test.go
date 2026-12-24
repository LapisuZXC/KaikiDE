package lang_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// switchable is a us,ru keyboard whose layout a test switches, with fcitx5
// beside it when fcitx is set.
type switchable struct {
	mu     sync.Mutex
	active int
	reads  int
	fcitx  bool
}

func (s *switchable) Keyboards(context.Context) ([]hypripc.Keyboard, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads++
	return []hypripc.Keyboard{{Layout: "us,ru", ActiveLayoutIndex: s.active, Main: true}}, nil
}

func (s *switchable) SwitchXKBLayout(_ context.Context, index int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active = index
	return nil
}

func (s *switchable) FcitxGroup(context.Context) (dbus.FcitxGroup, error) {
	if !s.fcitx {
		return dbus.FcitxGroup{}, errors.New("not running")
	}
	return dbus.FcitxGroup{Current: "keyboard-us", Methods: []dbus.FcitxInputMethod{{Name: "keyboard-us", Addon: "keyboard", Layout: "us"}}}, nil
}

func (s *switchable) FcitxSetInputMethod(context.Context, string) error { return nil }

func (s *switchable) readCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

// announcer is an event stream a test drives; closing end breaks it.
type announcer struct {
	events chan struct{}
	end    chan struct{}
}

func newAnnouncer() announcer {
	return announcer{events: make(chan struct{}), end: make(chan struct{})}
}

func (a announcer) follow(ctx context.Context, changed func()) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-a.end:
			return errors.New("stream ended")
		case <-a.events:
			changed()
		}
	}
}

// watchLang starts Watch and returns what the button would show now.
func watchLang(t *testing.T, kb *switchable, from lang.Announcers) func() string {
	t.Helper()
	var mu sync.Mutex
	var shown string
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	svc := lang.NewService(lang.Deps{XKB: kb, IM: kb})
	go func() {
		done <- svc.Watch(ctx, from, func(st lang.State, _ error) error {
			mu.Lock()
			defer mu.Unlock()
			current, _ := st.Current()
			shown = current.ID
			return nil
		})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Watch = %v, want nil after cancel", err)
		}
	})
	return func() string {
		synctest.Wait()
		mu.Lock()
		defer mu.Unlock()
		return shown
	}
}

func TestWatchShowsAnAnnouncedSwitchAtOnceAndRestsOtherwise(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		kb, layouts := &switchable{}, newAnnouncer()
		shown := watchLang(t, kb, lang.Announcers{Layouts: layouts.follow})
		if got := shown(); got != "xkb:us" {
			t.Fatalf("shown = %q, want xkb:us", got)
		}
		time.Sleep(time.Minute)
		if got := kb.readCount(); got > 8 {
			t.Errorf("%d reads in an idle minute, want a few", got)
		}
		_ = kb.SwitchXKBLayout(t.Context(), 1)
		layouts.events <- struct{}{}
		if got := shown(); got != "xkb:ru" {
			t.Errorf("shown = %q right after the event, want xkb:ru", got)
		}
	})
}

func TestWatchPollsWhatCannotAnnounce(t *testing.T) {
	t.Parallel()
	heard := func(context.Context) bool { return true }
	unheard := func(context.Context) bool { return false }
	for name, tc := range map[string]struct {
		fcitx, breaks, polls bool
		from                 func(layouts, methods announcer) lang.Announcers
	}{
		"no events at all": {polls: true, from: func(_, _ announcer) lang.Announcers { return lang.Announcers{} }},
		"layout events end": {breaks: true, polls: true, from: func(l, _ announcer) lang.Announcers {
			return lang.Announcers{Layouts: l.follow}
		}},
		"fcitx5 without a tray": {fcitx: true, polls: true, from: func(l, m announcer) lang.Announcers {
			return lang.Announcers{Layouts: l.follow, Methods: m.follow, MethodsHeard: unheard}
		}},
		"fcitx5 in a tray": {fcitx: true, from: func(l, m announcer) lang.Announcers {
			return lang.Announcers{Layouts: l.follow, Methods: m.follow, MethodsHeard: heard}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				kb, layouts := &switchable{fcitx: tc.fcitx}, newAnnouncer()
				shown := watchLang(t, kb, tc.from(layouts, newAnnouncer()))
				if tc.breaks {
					close(layouts.end)
				}
				shown()
				_ = kb.SwitchXKBLayout(t.Context(), 1)
				time.Sleep(time.Second)
				want := "xkb:us"
				if tc.polls {
					want = "xkb:ru"
				}
				if got := shown(); got != want {
					t.Errorf("shown = %q a second after an unannounced switch, want %q", got, want)
				}
			})
		})
	}
}

// Seen on a real desktop: the event came first, the new layout a moment later.
func TestWatchReadsAgainAfterAnEventThatCameEarly(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		kb, layouts := &switchable{}, newAnnouncer()
		shown := watchLang(t, kb, lang.Announcers{Layouts: layouts.follow})
		shown()
		layouts.events <- struct{}{}
		shown()
		_ = kb.SwitchXKBLayout(t.Context(), 1)
		time.Sleep(time.Second)
		if got := shown(); got != "xkb:ru" {
			t.Errorf("shown = %q a second after the event, want xkb:ru", got)
		}
	})
}
