package notify_test

import (
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

// A sender's oversized fields are cut on arrival, so neither memory nor the
// history file grows with them, and encoding always ends.
func TestOversizedFieldsAreCutOnArrival(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	huge := strings.Repeat("a", 50_000)
	s.Notify(notify.Incoming{AppName: huge, DesktopEntry: huge, AppIcon: huge, Summary: huge, Body: strings.Repeat("b", 100_000)})
	n := s.State().History[0]
	if len(n.App) > 256 || len(n.AppName) > 256 || len(n.AppIcon) > 1024 || len(n.Summary) > 1024 || len(n.Body) > 16*1024 {
		t.Errorf("kept sizes app %d name %d icon %d summary %d body %d", len(n.App), len(n.AppName), len(n.AppIcon), len(n.Summary), len(n.Body))
	}
	done := make(chan []byte, 1)
	go func() {
		raw, _ := notify.EncodeHistory([]notify.Notification{{ID: 1, App: huge, AppName: huge, AppIcon: huge, Time: time.Now()}}, time.Now())
		done <- raw
	}()
	select {
	case raw := <-done:
		if len(raw) > 4096+64 {
			t.Errorf("encoded %d bytes", len(raw))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("EncodeHistory did not return for oversized app fields")
	}
}

// A transient notification that does not pop up (DND, open hub, a rule) is
// done at once: nothing would ever release it.
func TestTransientWithoutPopupExpiresAtOnce(t *testing.T) {
	t.Parallel()
	bus := &fakeBus{}
	svc := notify.NewService(newStore(t), notify.ServiceDeps{Bus: bus})
	if err := svc.SetDNDMode("on"); err != nil {
		t.Fatal(err)
	}
	in := msg("Volume", "50%")
	in.Transient = true
	id := svc.Notify(in)
	if st := svc.State(); len(st.Popups) != 0 || len(st.History) != 0 {
		t.Errorf("state = %+v, want the transient gone", st)
	}
	if got := bus.got(); !slices.Equal(got, []string{"closed " + strconv.FormatUint(uint64(id), 10) + " 1"}) {
		t.Errorf("bus = %v, want it closed as expired", got)
	}
}

// Transients waiting for a popup that never comes (no shell) are capped.
func TestTransientsAreCapped(t *testing.T) {
	t.Parallel()
	bus := &fakeBus{}
	svc := notify.NewService(newStore(t), notify.ServiceDeps{Bus: bus, Publisher: &fakePub{}})
	for range 40 {
		in := msg("Volume", "x")
		in.Transient = true
		svc.Notify(in)
	}
	if st := svc.State(); len(st.Popups) != 32 {
		t.Errorf("%d transients kept, want 32", len(st.Popups))
	}
	if len(bus.got()) != 8 {
		t.Errorf("%d closed, want the 8 oldest", len(bus.got()))
	}
}

// A replacement follows the new transient hint.
func TestReplacementMovesAcrossTheTransientBoundary(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("Firefox", "1%")
	in.Transient = true
	id := s.Notify(in).Notification.ID
	up := msg("Firefox", "done")
	up.ReplacesID = id
	s.Notify(up)
	st := s.State()
	if len(st.History) != 1 || st.History[0].ID != id || len(st.Popups) != 0 {
		t.Fatalf("transient → kept: %+v", st)
	}
	back := msg("Firefox", "again")
	back.ReplacesID, back.Transient = id, true
	s.Notify(back)
	if st := s.State(); len(st.History) != 0 || !slices.Equal(st.Popups, []uint32{id}) {
		t.Errorf("kept → transient: %+v", st)
	}
}

// Every change carries a sequence number, so the shell can drop a state that
// arrives after a newer one; concurrent callers publish in order.
func TestStatesArePublishedInOrder(t *testing.T) {
	t.Parallel()
	pub := &orderPub{}
	svc := notify.NewService(newStore(t), notify.ServiceDeps{Publisher: pub})
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() { svc.Notify(msg("Telegram", "x")) })
	}
	wg.Wait()
	if len(pub.seqs) != 50 || !slices.IsSorted(pub.seqs) || pub.seqs[0] == 0 {
		t.Errorf("published seqs = %v, want 50 increasing", pub.seqs)
	}
}

type orderPub struct {
	mu   sync.Mutex
	seqs []uint64
}

func (p *orderPub) Changed(st notify.State) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.seqs = append(p.seqs, st.Seq)
}
func (p *orderPub) Popup(notify.Notification) {}

func TestSetRulesPublishesOnlyAChange(t *testing.T) {
	t.Parallel()
	pub := &fakePub{}
	svc := notify.NewService(newStore(t), notify.ServiceDeps{Publisher: pub})
	svc.SetRules(notify.Rules{"a": {Mute: true}})
	svc.SetRules(notify.Rules{"a": {Mute: true}})
	if pub.changes != 1 {
		t.Errorf("changes = %d, want 1", pub.changes)
	}
}

// A burst from one app rings once.
func TestSoundsAreRateLimitedPerApp(t *testing.T) {
	t.Parallel()
	svc, _, player := rulesService(t, notify.Rules{"telegram": {Popup: true, Sound: "message"}, "firefox": {Popup: true, Sound: "bell"}})
	for range 5 {
		svc.Notify(msg("Telegram", "x"))
	}
	svc.Notify(msg("Firefox", "y"))
	if got := player.got(); !slices.Equal(got, []string{"message", "bell"}) {
		t.Errorf("sounds = %v", got)
	}
}

func TestBarOfIsTheStoreBar(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	s.Notify(msg("Telegram", "x"))
	if a, b := notify.BarOf(s.State()), s.Bar(); a.Text != b.Text || a.Alt != b.Alt || a.Tooltip != b.Tooltip {
		t.Errorf("BarOf = %+v, Bar = %+v", a, b)
	}
}
