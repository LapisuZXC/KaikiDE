package notify_test

import (
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

// historyNowAt() is the fixed clock of these tests.
func historyNowAt() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }

func stored(id uint32, age time.Duration) notify.Notification {
	return notify.Notification{
		ID: id, App: "telegram", AppName: "Telegram", AppIcon: "telegram",
		Summary: "Yuki", Body: "hello", Urgency: notify.UrgencyNormal, ExpireMS: 5000,
		Image: "/run/user/1000/kaiki/notify/abc.png", Actions: []notify.Action{{ID: "default", Label: "Open"}},
		HasReply: true, ReplyPlaceholder: "Reply", Resident: true,
		Time: historyNowAt().Add(-age), Read: true,
	}
}

// What is kept on disk is text: no image (its file is gone with the session)
// and nothing a sender from a past session could still answer.
func TestHistoryRoundTripKeepsTextOnly(t *testing.T) {
	t.Parallel()
	raw, err := notify.EncodeHistory([]notify.Notification{stored(7, time.Hour)}, historyNowAt())
	if err != nil {
		t.Fatal(err)
	}
	got, err := notify.DecodeHistory(raw, historyNowAt())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d notifications, want 1", len(got))
	}
	n := got[0]
	if n.ID != 7 || n.App != "telegram" || n.AppName != "Telegram" || n.AppIcon != "telegram" || n.Summary != "Yuki" || n.Body != "hello" || !n.Read || !n.Time.Equal(historyNowAt().Add(-time.Hour)) {
		t.Errorf("text not kept: %+v", n)
	}
	if n.Image != "" || len(n.Actions) != 0 || n.HasReply || n.ReplyPlaceholder != "" || n.Resident || n.ExpireMS != -1 {
		t.Errorf("more than text kept: %+v", n)
	}
	if strings.Contains(string(raw), "abc.png") {
		t.Errorf("image path written: %s", raw)
	}
}

func TestHistoryDropsOldAndKeepsTheNewest200(t *testing.T) {
	t.Parallel()
	var ns []notify.Notification
	for i := range 250 {
		ns = append(ns, stored(uint32(1000-i), time.Duration(i)*time.Minute))
	}
	ns = append(ns, stored(1, 8*24*time.Hour)) // older than a week
	raw, err := notify.EncodeHistory(ns, historyNowAt())
	if err != nil {
		t.Fatal(err)
	}
	got, err := notify.DecodeHistory(raw, historyNowAt())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != notify.HistoryLimit || got[0].ID != 1000 || got[len(got)-1].ID != 801 {
		t.Errorf("kept %d, first %d, last %d; want the newest 200", len(got), got[0].ID, got[len(got)-1].ID)
	}

	// A week passes between runs: what aged out is not restored.
	got, err = notify.DecodeHistory(raw, historyNowAt().Add(7*24*time.Hour+time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("restored %d notifications older than a week", len(got))
	}
}

func TestHistoryCutsAnEntryTo4KB(t *testing.T) {
	t.Parallel()
	n := stored(3, time.Minute)
	n.Body = strings.Repeat("怪奇 ", 3000) // multibyte, ~21 KB
	raw, err := notify.EncodeHistory([]notify.Notification{n}, historyNowAt())
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 4096+64 {
		t.Errorf("file is %d bytes for one entry, want about 4 KB at most", len(raw))
	}
	got, err := notify.DecodeHistory(raw, historyNowAt())
	if err != nil || len(got) != 1 {
		t.Fatalf("decode: %v, %d", err, len(got))
	}
	if !strings.HasSuffix(got[0].Body, "…") || !strings.HasPrefix(got[0].Body, "怪奇 ") || !utf8Valid(got[0].Body) {
		t.Errorf("body not cut cleanly: %q…", got[0].Body[:min(40, len(got[0].Body))])
	}
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "\uFFFD") == s }

func TestDecodeHistoryRejectsWhatItCannotRead(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "not json", "null", `{"version":99,"history":[]}`} {
		if _, err := notify.DecodeHistory([]byte(raw), historyNowAt()); err == nil {
			t.Errorf("DecodeHistory(%q) = nil error", raw)
		}
	}
}

// Restored notifications come after anything already there, and new ids
// never reuse a restored one.
func TestRestoreKeepsIDsAhead(t *testing.T) {
	t.Parallel()
	s := newStore(t)
	s.Restore([]notify.Notification{stored(41, time.Hour), stored(40, 2*time.Hour)})
	arr := s.Notify(msg("Firefox", "new"))
	if arr.Notification.ID != 42 {
		t.Errorf("new id = %d, want 42", arr.Notification.ID)
	}
	if got := ids(s.State().History); !equalIDs(got, []uint32{42, 41, 40}) {
		t.Errorf("history = %v, want [42 41 40]", got)
	}
}

// An app may keep an id across a kaikid restart; ids given out after it must
// not be ones from before, even when no history says how far they went.
func TestIDsAreNotReusedAfterARestart(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	before := notify.NewStore(nil)
	before.StartIDs(start)
	var last uint32
	for range 50 {
		last = before.Notify(msg("mail", "old")).Notification.ID
	}

	after := notify.NewStore(nil)
	after.StartIDs(start.Add(time.Minute))
	if id := after.Notify(msg("chat", "new")).Notification.ID; id <= last {
		t.Errorf("first id after the restart = %d, already given out before it (up to %d)", id, last)
	}
	in := msg("mail", "progress")
	in.ReplacesID = last
	if arr := after.Notify(in); arr.Replaced {
		t.Errorf("an id from before the restart replaced %+v", arr.Notification)
	}
}

// A clock that is wrong at boot (before the epoch the ids count from) must
// not move the ids back below the restored history.
func TestStartIDsNeverGoesBack(t *testing.T) {
	t.Parallel()
	s := notify.NewStore(nil)
	s.Restore([]notify.Notification{stored(900, time.Hour)})
	s.StartIDs(time.Unix(0, 0))
	if id := s.Notify(msg("chat", "new")).Notification.ID; id != 901 {
		t.Errorf("id = %d, want 901, right after the restored one", id)
	}
}
