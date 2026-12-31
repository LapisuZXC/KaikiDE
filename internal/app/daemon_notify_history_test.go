package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func writeHistoryFile(t *testing.T, path string, ns ...notify.Notification) {
	t.Helper()
	raw, err := notify.EncodeHistory(ns, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(filepath.Clean(path)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Clean(path), raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func notifyStateOf(t *testing.T, sockPath string) notify.State {
	t.Helper()
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var st notify.State
	if err := c.Call(context.Background(), protocol.MethodNotifyState, nil, &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func historyNote(id uint32, summary string) notify.Notification {
	return notify.Notification{ID: id, App: "telegram", AppName: "Telegram", Summary: summary, Urgency: notify.UrgencyNormal, Time: time.Now().Add(-time.Hour)}
}

// kaikid restores the last session's notifications and writes every change
// back, so the hub survives a restart or a reboot.
func TestDaemonKeepsNotificationHistoryOnDisk(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "state", "kaiki", "notifications.json")
	writeHistoryFile(t, path, historyNote(9, "two"), historyNote(8, "one"))

	cancelD, doneD := startTestDaemon(t, sockPath)
	defer func() {
		cancelD()
		<-doneD
	}()
	st := notifyStateOf(t, sockPath)
	if len(st.History) != 2 || st.History[0].Summary != "two" || st.Unread != 2 {
		t.Fatalf("restored state = %+v, want the two notifications from disk", st)
	}

	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Call(context.Background(), protocol.MethodNotifyDismiss, map[string]any{"ids": []uint32{9}}, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		raw, err := os.ReadFile(filepath.Clean(path))
		if err == nil {
			if ns, err := notify.DecodeHistory(raw, time.Now()); err == nil && len(ns) == 1 && ns[0].ID == 8 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("history file after dismiss = %s, want only id 8", raw)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("history file mode = %v, %v; want 0600, it holds private text", info.Mode().Perm(), err)
	}
}

// "history": false keeps notifications in memory only, and nothing from
// before stays on disk.
func TestDaemonHistoryOffRemovesTheFile(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "state", "kaiki", "notifications.json")
	writeHistoryFile(t, path, historyNote(3, "secret"))
	writeHistoryFile(t, path+".broken", historyNote(2, "older secret"))
	settings := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "config", "kaiki", "notifications.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(`{"history": false}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cancelD, doneD := startTestDaemon(t, sockPath)
	if st := notifyStateOf(t, sockPath); len(st.History) != 0 {
		t.Errorf("restored %d notifications with history off", len(st.History))
	}
	cancelD()
	<-doneD
	for _, file := range []string{path, path + ".broken"} {
		if _, err := os.Stat(file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still there with history off: %v", filepath.Base(file), err)
		}
	}
}

// A file kaikid cannot read is kept aside, not overwritten, and kaikid
// starts with an empty history.
func TestDaemonSetsABrokenHistoryFileAside(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "state", "kaiki", "notifications.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	cancelD, doneD := startTestDaemon(t, sockPath)
	if st := notifyStateOf(t, sockPath); len(st.History) != 0 {
		t.Errorf("history = %d entries from a broken file", len(st.History))
	}
	cancelD()
	<-doneD
	if raw, err := os.ReadFile(filepath.Clean(path + ".broken")); err != nil || string(raw) != "{broken" {
		t.Errorf("broken file not kept aside: %q, %v", raw, err)
	}
	var f map[string]any
	if raw, err := os.ReadFile(filepath.Clean(path)); err == nil && json.Unmarshal(raw, &f) != nil {
		t.Errorf("history file after start is not valid JSON: %s", raw)
	}
}

// The copy set aside holds messages too, so it goes when the newest of them
// would have: the file was last written a week ago.
func TestDaemonDropsAnOldBrokenHistoryCopy(t *testing.T) {
	for _, tc := range []struct {
		name string
		age  time.Duration
		kept bool
	}{
		{"within the limit", notify.HistoryMaxAge - time.Hour, true},
		{"past the limit", notify.HistoryMaxAge + time.Hour, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sockPath := setupTestDaemonSocket(t)
			aside := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "state", "kaiki", "notifications.json.broken")
			writeHistoryFile(t, aside, historyNote(3, "secret"))
			written := time.Now().Add(-tc.age)
			if err := os.Chtimes(aside, written, written); err != nil {
				t.Fatal(err)
			}
			cancelD, doneD := startTestDaemon(t, sockPath)
			notifyStateOf(t, sockPath)
			cancelD()
			<-doneD
			if _, err := os.Stat(aside); (err == nil) != tc.kept {
				t.Errorf("copy kept = %t (%v), want %t", err == nil, err, tc.kept)
			}
		})
	}
}

// A request still being served when kaikid is told to stop may add a
// notification; the last write of the history comes after it.
func TestDaemonSavesHistoryAfterTheLastRequest(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	tmp := filepath.Dir(filepath.Dir(sockPath))
	log := fakeSystemTools(t, tmp)
	history := filepath.Join(tmp, "state", "kaiki", "notifications.json")

	cancelD, doneD := startTestDaemon(t, sockPath)
	c, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	refresh := map[string]any{"refresh": true}
	look := func() {
		t.Helper()
		if err := c.Call(context.Background(), protocol.MethodNotifySystem, refresh, nil); err != nil {
			t.Fatal(err)
		}
	}
	look()
	// kaikid looks once by itself at its start. That look must be over, or it reads
	// the units before the failed one and then takes the pipe: checks run one at a
	// time, so the second request ends after it.
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		raw, _ := os.ReadFile(filepath.Clean(log))
		if strings.Count(string(raw), "systemctl --user") >= 2 {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("kaikid did not look by itself: %s", raw)
		}
	}
	look()

	// The next check finds a failed system unit, then hangs on the user
	// units for as long as this end of the pipe is open.
	setFailed(t, tmp, "system", `[{"unit":"nfs.mount","description":"NFS share"}]`)
	pipe := filepath.Join(tmp, "failed-user.json")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	called := make(chan struct{})
	go func() {
		defer close(called)
		_ = c.Call(context.Background(), protocol.MethodNotifySystem, refresh, nil)
	}()
	hold, err := os.OpenFile(filepath.Clean(pipe), os.O_WRONLY, 0) // returns once the check reads it
	if err != nil {
		t.Fatal(err)
	}
	cancelD()
	// Room for a write that comes too early to show itself.
	for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(history); err == nil {
			break
		}
	}
	_ = hold.Close()
	<-doneD
	<-called

	raw, err := os.ReadFile(filepath.Clean(history))
	if err != nil || !strings.Contains(string(raw), "nfs.mount") {
		t.Errorf("history after the stop = %s, %v; want the notification about nfs.mount", raw, err)
	}
}
