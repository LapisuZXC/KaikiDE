package notify_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

// fakeBus records the signals the service sends to senders.
type fakeBus struct {
	mu     sync.Mutex
	events []string
}

func (b *fakeBus) add(s string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, s)
}

func (b *fakeBus) Closed(id uint32, reason notify.CloseReason) {
	b.add(fmt.Sprintf("closed %d %d", id, reason))
}
func (b *fakeBus) ActionInvoked(id uint32, action string) {
	b.add(fmt.Sprintf("action %d %s", id, action))
}
func (b *fakeBus) Replied(id uint32, text string) { b.add(fmt.Sprintf("replied %d %s", id, text)) }

func (b *fakeBus) got() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.events...)
}

// fakePub records what the shell would be told.
type fakePub struct {
	mu      sync.Mutex
	changes int
	last    notify.State
	popups  []uint32
}

func (p *fakePub) Changed(st notify.State) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.changes++
	p.last = st
}

func (p *fakePub) Popup(n notify.Notification) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.popups = append(p.popups, n.ID)
}

func newService(t *testing.T) (*notify.Service, *fakeBus, *fakePub, string) {
	t.Helper()
	bus, pub := &fakeBus{}, &fakePub{}
	dir := t.TempDir()
	svc := notify.NewService(newStore(t), notify.ServiceDeps{Bus: bus, Publisher: pub, ImageDir: dir})
	return svc, bus, pub, dir
}

func TestServiceNotifyPublishesStateAndPopup(t *testing.T) {
	t.Parallel()
	svc, bus, pub, _ := newService(t)
	id := svc.Notify(msg("A", "a"))
	if pub.changes != 1 || len(pub.last.History) != 1 || !slices.Equal(pub.popups, []uint32{id}) {
		t.Errorf("after Notify: changes=%d history=%d popups=%v", pub.changes, len(pub.last.History), pub.popups)
	}
	svc.SetHub(true)
	svc.Notify(msg("A", "seen"))
	if len(pub.popups) != 1 {
		t.Errorf("popups = %v, want none over the open hub", pub.popups)
	}
	if len(bus.got()) != 0 {
		t.Errorf("bus = %v, want no signal for arrivals", bus.got())
	}
}

func TestServiceTellsSendersWhyTheirNotificationClosed(t *testing.T) {
	t.Parallel()
	svc, bus, _, _ := newService(t)
	a := svc.Notify(msg("A", "a"))
	b := svc.Notify(msg("B", "b"))
	svc.CloseBySender(a)
	svc.Dismiss(b, 999)
	tr := msg("V", "vol")
	tr.Transient = true
	c := svc.Notify(tr)
	svc.Release(c)
	want := []string{
		fmt.Sprintf("closed %d %d", a, notify.ReasonClosed),
		fmt.Sprintf("closed %d %d", b, notify.ReasonDismissed),
		fmt.Sprintf("closed %d %d", c, notify.ReasonExpired),
	}
	if got := bus.got(); !slices.Equal(got, want) {
		t.Errorf("bus = %v, want %v", got, want)
	}
}

func TestServiceInvokeAndReplySignalThenClose(t *testing.T) {
	t.Parallel()
	svc, bus, _, _ := newService(t)
	in := msg("A", "a")
	in.Actions = []notify.Action{{ID: "default", Label: "Open"}}
	in.HasReply = true
	a := svc.Notify(in)
	b := svc.Notify(in)
	if err := svc.Invoke(a, "default"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Reply(b, "hi"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Invoke(a, "default"); !errors.Is(err, notify.ErrNotFound) {
		t.Errorf("second invoke err = %v, want ErrNotFound", err)
	}
	want := []string{
		fmt.Sprintf("action %d default", a),
		fmt.Sprintf("closed %d %d", a, notify.ReasonDismissed),
		fmt.Sprintf("replied %d hi", b),
		fmt.Sprintf("closed %d %d", b, notify.ReasonDismissed),
	}
	if got := bus.got(); !slices.Equal(got, want) {
		t.Errorf("bus = %v, want %v", got, want)
	}
}

func TestServiceRemovesImagesNothingShowsAnyMore(t *testing.T) {
	t.Parallel()
	svc, _, _, dir := newService(t)
	shared := filepath.Join(dir, "shared.png")
	own := filepath.Join(dir, "own.png")
	outside := filepath.Join(t.TempDir(), "user.png")
	for _, p := range []string{shared, own, outside} {
		if err := os.WriteFile(p, []byte("png"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	with := func(img string) notify.Incoming {
		in := msg("A", "a")
		in.Image = img
		return in
	}
	a := svc.Notify(with(shared))
	svc.Notify(with(shared))
	c := svc.Notify(with(own))
	d := svc.Notify(with(outside))

	svc.Dismiss(a, c, d)
	if _, err := os.Stat(shared); err != nil {
		t.Errorf("an image another notification still shows was removed: %v", err)
	}
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Errorf("an image nothing shows any more survived: %v", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Errorf("a sender's own file outside the image dir was removed: %v", err)
	}
	svc.DismissAll()
	if _, err := os.Stat(shared); !os.IsNotExist(err) {
		t.Errorf("the shared image survived Clear all: %v", err)
	}

	// A replacement with a new image drops the old one.
	first := filepath.Join(dir, "first.png")
	if err := os.WriteFile(first, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := svc.Notify(with(first))
	next := with(filepath.Join(dir, "next.png"))
	next.ReplacesID = id
	svc.Notify(next)
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Errorf("the replaced notification's old image survived: %v", err)
	}
}

func TestServiceTogglesAndModes(t *testing.T) {
	t.Parallel()
	svc, _, pub, _ := newService(t)
	if err := svc.SetDNDMode("toggle"); err != nil || !svc.State().DND {
		t.Errorf("toggle DND: %v, dnd=%v", err, svc.State().DND)
	}
	if err := svc.SetDNDMode("off"); err != nil || svc.State().DND {
		t.Errorf("DND off: %v, dnd=%v", err, svc.State().DND)
	}
	if err := svc.SetDNDMode("loud"); !errors.Is(err, notify.ErrBadMode) {
		t.Errorf("bad mode err = %v, want ErrBadMode", err)
	}
	if err := svc.SetHubMode("toggle"); err != nil || !svc.State().HubOpen {
		t.Errorf("toggle hub: %v, open=%v", err, svc.State().HubOpen)
	}
	before := pub.changes
	if err := svc.SetHubMode("open"); err != nil || pub.changes != before {
		t.Errorf("opening an open hub: %v, changes %d -> %d, want no change", err, before, pub.changes)
	}
	if err := svc.SetHubMode("close"); err != nil || svc.State().HubOpen {
		t.Errorf("close hub: %v, open=%v", err, svc.State().HubOpen)
	}
}

func TestServiceWithoutPortsStillWorks(t *testing.T) {
	t.Parallel()
	svc := notify.NewService(newStore(t), notify.ServiceDeps{})
	id := svc.Notify(msg("A", "a"))
	svc.Dismiss(id)
	if len(svc.State().History) != 0 {
		t.Error("a service without a bus or publisher must still keep state")
	}
}

func TestServiceHoldsPopupsButNotCriticalOnes(t *testing.T) {
	pub := &fakePub{}
	held := true
	svc := notify.NewService(notify.NewStore(nil), notify.ServiceDeps{Publisher: pub, HoldPopups: func() bool { return held }})

	svc.Notify(notify.Incoming{AppName: "chat", Summary: "waits"})
	critical := svc.Notify(notify.Incoming{AppName: "battery", Summary: "shows", Urgency: notify.UrgencyCritical})
	held = false
	after := svc.Notify(notify.Incoming{AppName: "chat", Summary: "shows again"})

	if want := []uint32{critical, after}; !slices.Equal(pub.popups, want) {
		t.Errorf("popups = %v, want %v", pub.popups, want)
	}
	if pub.last.Unread != 3 {
		t.Errorf("unread = %d, want all 3 in the hub", pub.last.Unread)
	}
}
