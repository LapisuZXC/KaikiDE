package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/syshealth"
)

func setNotifications(t *testing.T, client *ipc.Client, on bool) {
	t.Helper()
	mustCall(t, client, protocol.MethodFeaturesSet, map[string]any{"id": "notifications", "enabled": on}, nil)
}

func TestTheBellGoesWithTheNotifications(t *testing.T) {
	home := setupIsolatedEnv(t)
	if code, _, errOut := kaikiExit("feature", "off", "notifications"); code != 0 {
		t.Fatalf("off: %d %q", code, errOut)
	}
	if code, out, _ := kaikiExit("waybar", "notify"); code != 0 || !strings.Contains(out, `"text":""`) {
		t.Errorf("the bell stays: %d %q", code, out)
	}
	if code, _, errOut := kaikiExit("notify", "toggle"); code != 3 || !strings.Contains(errOut, "kaiki feature on notifications") {
		t.Errorf("notify toggle = %d %q", code, errOut)
	}
	raw, err := os.ReadFile("../../configs/defaults/waybar/config.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := kaikiExit("feature", "on", "notifications"); code != 0 {
		t.Fatalf("on: %d %q", code, errOut)
	}
	mustWriteAppFile(t, filepath.Join(home, "config", "waybar", "config.jsonc"), string(raw))
	if _, out, _ := kaikiExit("feature", "off", "--dry-run", "notifications"); strings.Contains(out, "does nothing then") {
		t.Errorf("the default bar has a leftover:\n%s", out)
	}
}

func TestMethodsOfOffNotificationsAreUnavailable(t *testing.T) {
	client, _ := settingsDaemon(t)
	src, err := os.ReadFile("../protocol/methods.go")
	if err != nil {
		t.Fatal(err)
	}
	methods := regexp.MustCompile(`"(v1/notify\.[a-z_]+)"`).FindAllStringSubmatch(string(src), -1)
	if len(methods) < 10 {
		t.Fatalf("found only %v", methods)
	}
	mustCall(t, client, protocol.MethodNotifyHub, map[string]any{"mode": "open"}, nil)
	setNotifications(t, client, false)
	for _, m := range methods {
		wantRPCCode(t, client, m[1], map[string]any{}, protocol.CodeUnavailable)
	}
	setNotifications(t, client, true)
	var st notify.State
	mustCall(t, client, protocol.MethodNotifyState, nil, &st)
	if st.HubOpen {
		t.Error("the hub came back open")
	}
}

// Do Not Disturb has no switch while the part is off, so it must not hold the
// sounds of the desktop then; it is back with the part.
func TestDNDDoesNotSilenceSoundsWhileNotificationsAreOff(t *testing.T) {
	client, _ := settingsDaemon(t)
	mustCall(t, client, protocol.MethodNotifyDND, map[string]any{"mode": "on"}, nil)
	outcome := func() string {
		var raw json.RawMessage
		mustCall(t, client, protocol.MethodSoundPlay, map[string]any{"event": "audio-volume-change"}, &raw)
		return string(raw)
	}
	held := outcome()
	setNotifications(t, client, false)
	if got := outcome(); got == held {
		t.Errorf("off, a sound is still %s", got)
	}
	setNotifications(t, client, true)
	if got := outcome(); got != held {
		t.Errorf("on again = %s, want %s", got, held)
	}
}

type recordingBus struct {
	sent [][]any
	err  error
}

func (b *recordingBus) CallWithContext(_ context.Context, _, _, _ string, args ...any) ([]any, error) {
	if b.err != nil {
		return nil, b.err
	}
	b.sent = append(b.sent, args)
	return []any{uint32(1)}, nil
}
func (*recordingBus) Close() error { return nil }

// A broken desktop is not a matter of taste: with the part off the message goes
// to whoever answers, also when they come late, with the command in place of a button nobody would hear.
func TestSystemProblemsGoOverTheBusWhileNotificationsAreOff(t *testing.T) {
	setupIsolatedEnv(t)
	t.Setenv("KAIKI_REPAIR_SCRIPT", "/opt/repair.sh")
	bus := &recordingBus{err: dbus.ErrUnavailable}
	kept := app.AnnounceBrokenWithNotificationsOff(dbus.NewClient(bus), syshealth.Broken{Problem: "the engine does not load"}, func() { bus.err = nil })
	if len(bus.sent) != 1 || kept != 0 {
		t.Fatalf("sent %v, kept %d", bus.sent, kept)
	}
	text := fmt.Sprint(bus.sent[0]...)
	if !strings.Contains(text, "the engine does not load") || !strings.Contains(text, "run: /opt/repair.sh") {
		t.Errorf("message = %s", text)
	}
}

func TestHistoryOutlivesOffNotificationsAndARestart(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	path := filepath.Join(filepath.Dir(filepath.Dir(sockPath)), "state", "kaiki", "notifications.json")
	writeHistoryFile(t, path, historyNote(1, "kept"))
	for _, on := range []bool{false, true} {
		cancel, done := startTestDaemon(t, sockPath)
		client, err := ipc.Dial(context.Background(), sockPath)
		if err != nil {
			t.Fatal(err)
		}
		setNotifications(t, client, on)
		_ = client.Close()
		if on {
			if st := notifyStateOf(t, sockPath); len(st.History) != 1 || st.History[0].Summary != "kept" {
				t.Errorf("history = %+v", st.History)
			}
		}
		cancel()
		<-done
	}
}
