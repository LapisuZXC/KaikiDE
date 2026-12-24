package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// With a shell on the socket, a key press goes through kaikid: starting qs costs
// more than everything else the press does.
func TestShellIsCalledThroughKaikid(t *testing.T) {
	_, cfgDir := settingsDaemon(t)
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	fakeBin(t, dir, "qs", log, "")
	fakeBin(t, dir, "brightnessctl", filepath.Join(dir, "other.log"), "amdgpu_bl1,backlight,6553,10%,65535")
	t.Setenv("PATH", dir)

	run := func(args ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
	}

	run("ui", "--mode=pretty", "keybinds")
	if raw, _ := os.ReadFile(filepath.Clean(log)); strings.TrimSpace(string(raw)) != "qs ipc -c kaiki call kaiki toggle keybinds" {
		t.Errorf("nobody listens on the socket, qs calls = %q, want the panel opened with qs", raw)
	}
	if err := os.Remove(log); err != nil {
		t.Fatal(err)
	}

	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicShell)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"ui", "--mode=pretty", "keybinds"}, `{"target":"kaiki","function":"toggle","args":["keybinds"]}`},
		{[]string{"ui", "apps"}, `{"target":"apps","function":"toggle"}`},
		{[]string{"osd", "brightness", "down"}, `{"target":"osd","function":"level","args":["brightness","10","false"]}`},
	} {
		run(tc.args...)
		ev, err := sub.Next(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		if err := json.Compact(&got, ev.Data); err != nil || ev.Type != "call" || got.String() != tc.want {
			t.Errorf("%v sent %s %s, want call %s (%v)", tc.args, ev.Type, got.String(), tc.want, err)
		}
	}
	if raw, err := os.ReadFile(filepath.Clean(log)); err == nil {
		t.Errorf("qs ran although the shell was listening: %q", raw)
	}
}
