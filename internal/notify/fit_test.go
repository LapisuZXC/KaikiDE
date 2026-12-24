package notify_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

func marshalled(t *testing.T, v any) int {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return len(raw)
}

// The socket's clients refuse a line over 1 MiB, so a full history of the
// largest notifications must stay under it, whatever the text is made of.
func TestFullHistoryFitsOneLine(t *testing.T) {
	t.Parallel()
	actions := make([]notify.Action, 500)
	for i := range actions {
		actions[i] = notify.Action{ID: "act", Label: strings.Repeat("b", 5000)}
	}
	for name, fill := range map[string]string{
		"plain text":         "a",
		"markup":             "<b>x</b> ",
		"escaped characters": "&\"\n",
		"control characters": "\x01",
		"wide characters":    "日本",
	} {
		s := newStore(t)
		for range 250 {
			big := strings.Repeat(fill, 20000)
			s.Notify(notify.Incoming{
				AppName: big, DesktopEntry: big, AppIcon: big, Summary: big, Body: big, Image: big,
				ReplyPlaceholder: big, HasReply: true, Actions: actions, Urgency: notify.UrgencyNormal, ExpireMS: -1,
			})
		}
		st := s.State().Fit()
		if len(st.History) != 200 {
			t.Errorf("%s: %d notifications left, want all 200", name, len(st.History))
		}
		if n := marshalled(t, st); n > 1_000_000 {
			t.Errorf("%s: state is %d bytes, want it under a 1 MiB line with room to spare", name, n)
		}
		// The popup event carries one notification whole.
		if n := marshalled(t, s.State().History[0]); n > 500_000 {
			t.Errorf("%s: one notification is %d bytes", name, n)
		}
	}
}

// Only what does not fit is cut: the newest notifications keep their text,
// and the cut ones say so and keep their buttons.
func TestFitCutsTheOldestFirst(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("mail", "long")
	in.Body = strings.Repeat("word ", 3000)
	in.Actions = []notify.Action{{ID: "default", Label: "Open"}}
	for range 200 {
		s.Notify(in)
	}
	full := s.State()
	st := s.State().Fit()
	if st.History[0].Body != in.Body {
		t.Errorf("the newest body was cut to %d bytes", len(st.History[0].Body))
	}
	old := st.History[199]
	if !strings.HasSuffix(old.Body, "…") || len(old.Body) < 1000 || len(old.Actions) != 1 || old.Summary != "long" {
		t.Errorf("oldest = body of %d bytes, %d actions, summary %q; want a cut body and the rest kept", len(old.Body), len(old.Actions), old.Summary)
	}
	if full.History[199].Body != in.Body || s.State().History[199].Body != in.Body {
		t.Error("fitting the state changed the store")
	}
}

func TestFitLeavesAnOrdinaryStateAlone(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	in := msg("mail", "hello")
	in.Body = "see <b>this</b> & that"
	for range 200 {
		s.Notify(in)
	}
	if a, b := marshalled(t, s.State()), marshalled(t, s.State().Fit()); a != b {
		t.Errorf("an ordinary state went from %d to %d bytes", a, b)
	}
}

// A restored body is short enough for the file, but its rich text comes on
// top of that.
func TestRestoredHistoryFits(t *testing.T) {
	t.Parallel()
	ns := make([]notify.Notification, 0, 200)
	for i := range uint32(200) {
		n := stored(i+1, time.Hour)
		n.Body = strings.Repeat("&lt;", 5000)
		n.Read = false
		ns = append(ns, n)
	}
	raw, err := notify.EncodeHistory(ns, historyNowAt())
	if err != nil {
		t.Fatal(err)
	}
	back, err := notify.DecodeHistory(raw, historyNowAt())
	if err != nil {
		t.Fatal(err)
	}
	s := newStore(t)
	s.Restore(back)
	if n := marshalled(t, s.State().Fit()); n > 1_000_000 {
		t.Errorf("state is %d bytes, want it under a 1 MiB line", n)
	}
}

// A state goes to the shell on every change, so fitting a full history must
// not encode each notification again to learn its size.
func TestFitDoesNotMeasureAgain(t *testing.T) {
	s := newStore(t)
	for range 200 {
		s.Notify(notify.Incoming{AppName: "Chat", Summary: "Hello", Body: strings.Repeat("a", 500), Urgency: notify.UrgencyNormal, ExpireMS: -1})
	}
	st := s.State()
	if n := testing.AllocsPerRun(20, func() { st.Fit() }); n > 5 {
		t.Errorf("Fit makes %.0f allocations for a history that fits", n)
	}
}
