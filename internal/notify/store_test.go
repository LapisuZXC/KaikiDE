package notify_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

func newStore(t *testing.T) *notify.Store {
	t.Helper()
	at := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
	return notify.NewStore(func() time.Time {
		at = at.Add(time.Second)
		return at
	})
}

func msg(app, summary string) notify.Incoming {
	return notify.Incoming{AppName: app, Summary: summary, Urgency: notify.UrgencyNormal, ExpireMS: -1}
}

func ids(ns []notify.Notification) []uint32 {
	out := make([]uint32, 0, len(ns))
	for _, n := range ns {
		out = append(out, n.ID)
	}
	return out
}

func equalIDs(a, b []uint32) bool {
	return slices.Equal(a, b)
}

func TestNotifyKeepsNewestFirstAndUnread(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	a := s.Notify(msg("Telegram", "one"))
	b := s.Notify(msg("Firefox", "two"))
	if a.Notification.ID == 0 || b.Notification.ID <= a.Notification.ID {
		t.Fatalf("ids = %d, %d; want increasing from 1", a.Notification.ID, b.Notification.ID)
	}
	if !a.Popup || a.Replaced {
		t.Errorf("first arrival = %+v, want a popup that replaced nothing", a)
	}
	st := s.State()
	if got := ids(st.History); !equalIDs(got, []uint32{b.Notification.ID, a.Notification.ID}) {
		t.Errorf("history = %v, want newest first", got)
	}
	if st.Unread != 2 || st.CriticalUnread {
		t.Errorf("unread = %d critical = %v, want 2 and false", st.Unread, st.CriticalUnread)
	}
	if st.History[1].App != "telegram" {
		t.Errorf("app key = %q, want the lowercased app name", st.History[1].App)
	}
}

func TestAppKeyPrefersDesktopEntry(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("Telegram Desktop", "x")
	in.DesktopEntry = "org.telegram.desktop"
	if got := s.Notify(in).Notification.App; got != "org.telegram.desktop" {
		t.Errorf("app = %q, want the desktop entry", got)
	}
	if got := s.Notify(notify.Incoming{}).Notification; got.App != "unknown" || got.AppName != "unknown" {
		t.Errorf("nameless app = %q/%q, want unknown", got.App, got.AppName)
	}
}

func TestReplaceKeepsIDAndPlaceAndPopsAgain(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	dl := s.Notify(msg("Telegram", "10%")).Notification
	other := s.Notify(msg("Firefox", "page")).Notification
	s.SetHub(true)
	s.SetHub(false) // closing the hub marks everything read

	in := msg("Telegram", "100%")
	in.ReplacesID = dl.ID
	got := s.Notify(in)
	if !got.Replaced || got.Notification.ID != dl.ID || !got.Popup {
		t.Fatalf("replacement = %+v, want the same id, replaced, popping up again", got)
	}
	st := s.State()
	if h := ids(st.History); !equalIDs(h, []uint32{other.ID, dl.ID}) {
		t.Errorf("history = %v, want the replaced one kept in its place", h)
	}
	if st.History[1].Summary != "100%" || st.History[1].Read {
		t.Errorf("replaced = %+v, want the new text and unread", st.History[1])
	}
}

func TestReplacingAnUnknownIDIsANewNotification(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("Telegram", "x")
	in.ReplacesID = 999
	got := s.Notify(in)
	if got.Replaced || got.Notification.ID == 999 {
		t.Errorf("arrival = %+v, want a new id", got)
	}
}

func TestTransientPopsUpButIsNeverKept(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("Volume", "50%")
	in.Transient = true
	got := s.Notify(in)
	if !got.Popup {
		t.Fatal("a transient notification must pop up")
	}
	if n := len(s.State().History); n != 0 {
		t.Errorf("history has %d entries, want none", n)
	}
	if _, ok := s.Get(got.Notification.ID); !ok {
		t.Error("the popup must still find its transient notification")
	}
	if _, ok := s.Release(got.Notification.ID); !ok {
		t.Error("Release must forget a transient notification")
	}
	if _, ok := s.Get(got.Notification.ID); ok {
		t.Error("a released transient notification is still there")
	}
	kept := s.Notify(msg("Telegram", "kept")).Notification
	if _, ok := s.Release(kept.ID); ok {
		t.Error("Release must leave a kept notification in the history")
	}
}

func TestCloseBySenderRemovesIt(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	n := s.Notify(msg("Telegram", "x")).Notification
	if _, ok := s.Close(n.ID); !ok {
		t.Fatal("Close of a known id must report it")
	}
	if len(s.State().History) != 0 {
		t.Error("a notification the sender closed is still in the history")
	}
	if _, ok := s.Close(n.ID); ok {
		t.Error("Close of an unknown id must report nothing")
	}
}

func TestDismissRemovesExactlyTheGivenIDs(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	a := s.Notify(msg("A", "a")).Notification
	b := s.Notify(msg("B", "b")).Notification
	c := s.Notify(msg("C", "c")).Notification
	gone := s.Dismiss(a.ID, c.ID, 12345)
	if got := ids(gone); !equalIDs(got, []uint32{a.ID, c.ID}) {
		t.Errorf("dismissed = %v, want %v and the unknown id skipped", got, []uint32{a.ID, c.ID})
	}
	if h := ids(s.State().History); !equalIDs(h, []uint32{b.ID}) {
		t.Errorf("history = %v, want only %d", h, b.ID)
	}
	if gone := s.DismissAll(); len(gone) != 1 || len(s.State().History) != 0 {
		t.Errorf("DismissAll = %v, history left %d", ids(gone), len(s.State().History))
	}
}

func TestDoNotDisturbLetsOnlyCriticalPopUp(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	if !s.SetDND(true) || s.SetDND(true) {
		t.Error("SetDND must report a change only once")
	}
	if s.Notify(msg("A", "quiet")).Popup {
		t.Error("a normal notification popped up during Do Not Disturb")
	}
	crit := msg("A", "fire")
	crit.Urgency = notify.UrgencyCritical
	if !s.Notify(crit).Popup {
		t.Error("a critical notification must break through Do Not Disturb")
	}
	if n := len(s.State().History); n != 2 {
		t.Errorf("history = %d, want both kept", n)
	}
}

func TestNothingPopsUpOverTheOpenHub(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	s.SetHub(true)
	got := s.Notify(msg("A", "seen"))
	if got.Popup || !got.Notification.Read {
		t.Errorf("arrival with the hub open = %+v, want no popup and read", got)
	}
}

func TestClosingTheHubMarksEverythingRead(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	s.Notify(msg("A", "a"))
	if s.SetHub(false) {
		t.Error("closing a closed hub is no change")
	}
	if !s.SetHub(true) || s.State().Unread != 1 {
		t.Fatal("opening the hub must not mark anything read yet")
	}
	s.SetHub(false)
	if u := s.State().Unread; u != 0 {
		t.Errorf("unread after closing the hub = %d, want 0", u)
	}
}

func TestInvokeDismissesUnlessResident(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("A", "a")
	in.Actions = []notify.Action{{ID: "default", Label: "Open"}, {ID: "reply", Label: "Reply"}}
	n := s.Notify(in).Notification
	if _, _, err := s.Invoke(n.ID, "nope"); !errors.Is(err, notify.ErrNoSuchAction) {
		t.Errorf("unknown action err = %v, want ErrNoSuchAction", err)
	}
	if _, removed, err := s.Invoke(n.ID, "default"); err != nil || !removed {
		t.Errorf("invoke = removed %v, %v; want a non-resident notification removed", removed, err)
	}
	if _, _, err := s.Invoke(n.ID, "default"); !errors.Is(err, notify.ErrNotFound) {
		t.Errorf("invoke after removal err = %v, want ErrNotFound", err)
	}

	in.Resident = true
	r := s.Notify(in).Notification
	if _, removed, err := s.Invoke(r.ID, "default"); err != nil || removed {
		t.Errorf("resident invoke = removed %v, %v; want it kept", removed, err)
	}
}

func TestReplyNeedsInlineReplyAndRemovesIt(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	plain := s.Notify(msg("A", "a")).Notification
	if _, err := s.Reply(plain.ID); !errors.Is(err, notify.ErrNoReply) {
		t.Errorf("reply without inline reply err = %v, want ErrNoReply", err)
	}
	in := msg("A", "b")
	in.HasReply = true
	r := s.Notify(in).Notification
	if _, err := s.Reply(r.ID); err != nil {
		t.Fatalf("reply err = %v", err)
	}
	if _, ok := s.Get(r.ID); ok {
		t.Error("a replied notification is still in the history")
	}
}

func TestHistoryIsCappedAndReportsWhatFellOff(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	first := s.Notify(msg("A", "first")).Notification
	for i := 1; i < notify.HistoryLimit; i++ {
		if ev := s.Notify(msg("A", "more")).Evicted; len(ev) != 0 {
			t.Fatalf("evicted %v before the history was full", ids(ev))
		}
	}
	got := s.Notify(msg("A", "one too many"))
	if e := ids(got.Evicted); !equalIDs(e, []uint32{first.ID}) {
		t.Errorf("evicted = %v, want the oldest (%d)", e, first.ID)
	}
	if n := len(s.State().History); n != notify.HistoryLimit {
		t.Errorf("history = %d, want %d", n, notify.HistoryLimit)
	}
}

func TestUrgencyFromByte(t *testing.T) {
	t.Parallel()
	for b, want := range map[byte]notify.Urgency{0: notify.UrgencyLow, 1: notify.UrgencyNormal, 2: notify.UrgencyCritical, 9: notify.UrgencyCritical} {
		if got := notify.UrgencyFromByte(b); got != want {
			t.Errorf("UrgencyFromByte(%d) = %q, want %q", b, got, want)
		}
	}
}

func TestStateIsACopy(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("A", "a")
	in.Actions = []notify.Action{{ID: "default", Label: "Open"}}
	s.Notify(in)
	st := s.State()
	st.History[0].Summary = "changed"
	st.History[0].Actions[0].Label = "changed"
	again := s.State().History[0]
	if again.Summary != "a" || again.Actions[0].Label != "Open" {
		t.Errorf("State leaked internal entries: %+v", again)
	}
}
