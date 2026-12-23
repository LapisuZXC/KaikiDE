package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

func TestRunCLIMenuPowerListAndCancel(t *testing.T) {
	setupIsolatedEnv(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"menu", "--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "kaiki menu") {
		t.Fatalf("menu --help code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"menu", "--json", "power", "--list", "--picker=tui"}, &stdout, &stderr); code != 0 {
		t.Fatalf("menu power --list code=%d err=%q", code, stderr.String())
	}
	var actions []menu.PowerAction
	if err := json.Unmarshal(stdout.Bytes(), &actions); err != nil {
		t.Fatalf("decode power actions: %v", err)
	}
	if len(actions) != 6 || actions[0].ID != "cancel" {
		t.Errorf("actions = %+v, want 6 actions starting with cancel", actions)
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"menu", "power", "--action=cancel"}, &stdout, &stderr); code != 0 {
		t.Fatalf("power cancel code=%d, want 0 (stderr=%q)", code, stderr.String())
	}
}

func TestRunCLIMenuKeybindsListAndPowerGuard(t *testing.T) {
	setupIsolatedEnv(t)

	var stdout, stderr bytes.Buffer
	args := []string{"menu", "--json", "keybinds", "--list", "--picker=tui", "--category=configuration", "--query=theme"}
	if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("menu keybinds --list code=%d err=%q", code, stderr.String())
	}
	var entries []menu.KeybindEntry
	if err := json.Unmarshal(stdout.Bytes(), &entries); err != nil {
		t.Fatalf("decode keybinds: %v", err)
	}
	if len(entries) != 1 || entries[0].Keys != "SUPER+SHIFT+T" {
		t.Errorf("entries = %+v, want SUPER+SHIFT+T", entries)
	}

	stdout.Reset()
	stderr.Reset()
	code := app.RunCLI(context.Background(), []string{"menu", "power", "--action=reboot"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "confirmation") {
		t.Fatalf("unconfirmed reboot code=%d stderr=%q, want code 2 with confirmation error", code, stderr.String())
	}
}

func TestRunCLIMenuBadArgsAndUnavailableTools(t *testing.T) {
	setupIsolatedEnv(t)
	t.Setenv("PATH", t.TempDir())

	for _, bad := range [][]string{
		{"menu", "bogus"},
		{"menu", "power", "extra"},
		{"menu", "power", "--list", "--picker=invalid"},
		{"menu", "wifi", "extra"},
		{"menu", "keybinds", "--list", "--category=nope"},
		{"menu", "keybinds", "--list", "--category=media"},
		{"menu", "keybinds", "--list", "--category=tools"},
		{"menu", "keybinds", "--list", "--category=rice"},
		{"menu", "keybinds", "--list", "--picker=invalid"},
		{"menu", "clip", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), bad, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code=%d, want 2 (stderr=%q)", bad, code, stderr.String())
		}
	}

	for _, unavail := range [][]string{
		{"menu", "wifi", "--list"},
		{"menu", "clip", "--list"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), unavail, &stdout, &stderr); code != 1 {
			t.Errorf("RunCLI(%v) without tools code=%d, want 1 (stderr=%q)", unavail, code, stderr.String())
		}
	}

	ctxCanceled, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(ctxCanceled, []string{"menu", "keybinds", "--picker=tui"}, &stdout, &stderr); code != 1 {
		t.Errorf("RunCLI(menu keybinds --picker=tui) with canceled ctx code=%d, want 1 (stderr=%q)", code, stderr.String())
	}
}

func TestRunCLIMenuNMCLILocaleAndWLCopyNoHang(t *testing.T) {
	setupIsolatedEnv(t)
	binDir := t.TempDir()
	t.Setenv("PATH", binDir+":"+os.Getenv("PATH"))
	t.Setenv("LANG", "ru_RU.UTF-8")
	t.Setenv("LC_ALL", "ru_RU.UTF-8")

	writeExecScript(t, binDir, "nmcli", `#!/bin/sh
if [ "$LC_ALL" != "C.UTF-8" ] || [ "$LANGUAGE" != "C" ]; then
  echo "bad locale: LC_ALL=$LC_ALL LANGUAGE=$LANGUAGE" >&2
  exit 1
fi
case "$*" in
  "-t -f WIFI g") echo "enabled" ;;
  "-t -f UUID,TYPE,TIMESTAMP,ACTIVE connection show") echo "" ;;
  "-t -f ACTIVE,SSID,SIGNAL,SECURITY device wifi list") echo "yes:Кафе\\:5G:90:WPA2" ;;
esac
`)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"menu", "--json", "wifi", "--list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("wifi --list under ru_RU.UTF-8 code=%d err=%q", code, stderr.String())
	}
	var state menu.WiFiState
	if err := json.Unmarshal(stdout.Bytes(), &state); err != nil {
		t.Fatalf("decode wifi state: %v", err)
	}
	if !state.Enabled || state.ActiveSSID != "Кафе:5G" {
		t.Fatalf("state = %+v, want enabled Кафе:5G", state)
	}

	// Simulate wl-copy forking a background daemon that keeps stdout/stderr open.
	writeExecScript(t, binDir, "cliphist", `#!/bin/sh
if [ "$1" = "list" ]; then printf '7\thello\n'; fi
if [ "$1" = "decode" ]; then printf 'hello'; fi
`)
	pidFile := filepath.Join(binDir, "wlcopy.pid")
	writeExecScript(t, binDir, "wl-copy", "#!/bin/sh\ncat >/dev/null\n(sleep 10) &\necho $! > "+pidFile+"\nexit 0\n")
	t.Cleanup(func() {
		//nolint:gosec // G304: temporary pid file path created inside t.TempDir().
		raw, err := os.ReadFile(pidFile)
		if err != nil {
			return
		}
		if pid, convErr := strconv.Atoi(strings.TrimSpace(string(raw))); convErr == nil && pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	writeExecScript(t, binDir, "fuzzel", `#!/bin/sh
echo "0"
`)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(ctx, []string{"menu", "clip", "--picker=fuzzel"}, &stdout, &stderr); code != 0 {
		t.Fatalf("clip copy with forking wl-copy code=%d err=%q", code, stderr.String())
	}
}

// nmcli --ask repeats its question for as long as the network refuses the
// password, up to its own limit of 90 s, although its stdin has ended.
func TestRunCLIMenuWiFiStopsAtARefusedPassword(t *testing.T) {
	setupIsolatedEnv(t)
	binDir := t.TempDir()
	t.Setenv("PATH", binDir+":/usr/bin:/bin")
	writeExecScript(t, binDir, "nmcli", `#!/bin/sh
case "$*" in
--ask*)
	while :; do
		echo "Passwords or encryption keys are required to access the wireless network 'Cafe'."
		read -r pw
		sleep 0.1
	done ;;
*"WIFI g") echo enabled ;;
*"wifi list"*) echo "no:Cafe:60:WPA2" ;;
esac
`)
	writeExecScript(t, binDir, "rofi", `#!/bin/sh
case "$*" in *-password*) echo wrong-one; exit ;; esac
awk '/Cafe/ { print NR - 1; exit }'
`)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(ctx, []string{"menu", "wifi", "--picker=rofi"}, &stdout, &stderr)
	if code == 0 || ctx.Err() != nil || !strings.Contains(stderr.String(), "password was not accepted") {
		t.Errorf("code=%d ctx=%v out=%q err=%q, want a refused password at once", code, ctx.Err(), stdout.String(), stderr.String())
	}
}

func writeExecScript(t *testing.T, dir, name, body string) {
	t.Helper()
	p := filepath.Join(dir, name)
	//nolint:gosec // G306: temporary executable test script inside t.TempDir().
	if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}
