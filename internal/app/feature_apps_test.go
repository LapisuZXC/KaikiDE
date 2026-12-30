package app_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func TestTheAppsButtonGoesWithTheHub(t *testing.T) {
	setupIsolatedEnv(t)
	if code, out, _ := kaikiExit("waybar", "apps"); code != 0 || !strings.Contains(out, "󰀻") {
		t.Fatalf("on: %d %q", code, out)
	}
	if code, _, errOut := kaikiExit("feature", "off", "apps-hub"); code != 0 {
		t.Fatalf("off: %d %q", code, errOut)
	}
	if code, out, _ := kaikiExit("waybar", "apps"); code != 0 || !strings.Contains(out, `"text":""`) {
		t.Errorf("off, the button stays: %d %q", code, out)
	}
	if code, _, errOut := kaikiExit("ui", "apps"); code != 0 || !strings.Contains(errOut, "kaiki feature on apps-hub") {
		t.Errorf("ui apps = %d %q", code, errOut)
	}
}

func TestMethodsOfAnOffAppsHubAreUnavailable(t *testing.T) {
	sockPath := setupTestDaemonSocket(t)
	startAppsFakeHypr(t, filepath.Dir(sockPath))
	cancel, done := startTestDaemon(t, sockPath)
	t.Cleanup(func() { cancel(); <-done })
	client, err := ipc.Dial(context.Background(), sockPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	mustCall(t, client, protocol.MethodAppsWindows, nil, nil)
	mustCall(t, client, protocol.MethodFeaturesSet, map[string]any{"id": "apps-hub", "enabled": false}, nil)
	for _, method := range []string{protocol.MethodAppsWindows, protocol.MethodAppsFocus, protocol.MethodAppsClose, protocol.MethodAppsSwitch} {
		wantRPCCode(t, client, method, map[string]any{"address": "0xa1", "id": 2}, protocol.CodeUnavailable)
	}
}

// A button with a fixed text cannot hide, so the dry run names it.
func TestDryRunNamesAnAppsButtonThatStays(t *testing.T) {
	home := setupIsolatedEnv(t)
	bar := filepath.Join(home, "config", "waybar", "config.jsonc")
	raw, err := os.ReadFile("../../configs/defaults/waybar/config.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	mustWriteAppFile(t, bar, string(raw))
	if _, out, _ := kaikiExit("feature", "off", "--dry-run", "apps-hub"); strings.Contains(out, "does nothing then") {
		t.Errorf("the default bar has a leftover:\n%s", out)
	}
	for _, exec := range []string{"kaiki waybar pomodoro 2>/dev/null", "uwsm app -- ~/.local/bin/kaiki waybar pomodoro"} {
		mustWriteAppFile(t, bar, "{\n  \"custom/x\": {\n    \"exec\": \""+exec+"\",\n    \"on-click\": \"kaiki pomodoro toggle\"\n  }\n}\n")
		if _, out, _ := kaikiExit("feature", "off", "--dry-run", "calendar"); strings.Contains(out, "does nothing then") {
			t.Errorf("a cell of %q hides itself and is named:\n%s", exec, out)
		}
	}
	mustWriteAppFile(t, bar, "{\n  \"custom/apps\": {\n    \"format\": \"x\",\n    \"on-click\": \"kaiki ui apps\"\n  }\n}\n")
	if _, out, _ := kaikiExit("feature", "off", "--dry-run", "apps-hub"); !strings.Contains(out, `on-click of "custom/apps" in `) || !strings.Contains(out, "config.jsonc:4") {
		t.Errorf("the old button is not named:\n%s", out)
	}
}
