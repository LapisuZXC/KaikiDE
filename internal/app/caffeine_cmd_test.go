package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
)

func TestCaffeineStatusIsOffWithoutAHolder(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	var out, errOut bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"caffeine", "status"}, &out, &errOut); code != 0 {
		t.Fatalf("exit = %d, stderr %q", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != "off" {
		t.Errorf("status = %q, want off", out.String())
	}
	// Turning it off when it is off is fine and starts nothing.
	out.Reset()
	if code := app.RunCLI(context.Background(), []string{"caffeine", "off"}, &out, &errOut); code != 0 {
		t.Fatalf("off exit = %d, stderr %q", code, errOut.String())
	}
}

func TestCaffeineUsage(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	for _, args := range [][]string{{"caffeine", "bogus"}, {"caffeine", "status", "extra"}} {
		var out, errOut bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &out, &errOut); code != 2 {
			t.Errorf("%v: exit = %d, want 2", args, code)
		}
		if !strings.Contains(errOut.String(), "Usage: kaiki caffeine") {
			t.Errorf("%v: stderr = %q, want usage", args, errOut.String())
		}
	}
	var out, errOut bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"caffeine", "--help"}, &out, &errOut); code != 0 {
		t.Errorf("--help exit = %d", code)
	}
}

func TestWaybarBatteryPrintsOneModuleLine(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())

	var out, errOut bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"waybar", "battery"}, &out, &errOut); code != 0 {
		t.Fatalf("exit = %d, stderr %q", code, errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("want one line, got %q", out.String())
	}
	var m struct {
		Text    string `json:"text"`
		Tooltip string `json:"tooltip"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &m); err != nil || m.Text == "" || !strings.Contains(m.Tooltip, "Caffeine") {
		t.Fatalf("line %q: %+v, %v", lines[0], m, err)
	}
}
