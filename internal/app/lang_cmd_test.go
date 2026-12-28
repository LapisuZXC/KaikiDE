package app_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// isolateInputSources hides Hyprland and the session bus, so no test can read or
// switch the input method of the desktop it runs on.
func isolateInputSources(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_RUNTIME_DIR", tmp)
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+filepath.Join(tmp, "no-bus"))
	return tmp
}

func TestLangHelpAndUsage(t *testing.T) {
	isolateInputSources(t)

	var out, errOut bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"lang", "--help"}, &out, &errOut); code != 0 || !strings.Contains(out.String(), "Usage: kaiki lang") {
		t.Fatalf("lang --help: code=%d out=%q", code, out.String())
	}
	for _, args := range [][]string{{"lang", "bogus"}, {"lang", "set"}, {"lang", "next", "extra"}} {
		out.Reset()
		errOut.Reset()
		if code := app.RunCLI(context.Background(), args, &out, &errOut); code != 2 || !strings.Contains(errOut.String(), "Usage: kaiki lang") {
			t.Errorf("%v: code=%d stderr=%q, want 2 and usage", args, code, errOut.String())
		}
	}
}

func TestLangWithoutAnyInputSource(t *testing.T) {
	isolateInputSources(t)

	for _, args := range [][]string{{"lang"}, {"lang", "--json", "current"}, {"lang", "set", "--dry-run", "xkb:us"}} {
		var out, errOut bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "no input source") {
			t.Errorf("%v: code=%d stderr=%q, want 1 and no input source", args, code, errOut.String())
		}
	}
}

func TestUILangFallsBackWithoutQuickshell(t *testing.T) {
	isolateInputSources(t)
	t.Setenv("PATH", t.TempDir())

	var out, errOut bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"ui", "lang"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "no input source") {
		t.Errorf("ui lang: code=%d stderr=%q, want 1 from the next-language fallback", code, errOut.String())
	}
}

func TestDaemonLangRPCs(t *testing.T) {
	tmp := isolateInputSources(t)
	sock := filepath.Join(tmp, "kaiki-lang.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var stdout, stderr bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- app.RunDaemon(ctx, []string{"--socket=" + sock}, &stdout, &stderr, app.Hardware{}) }()
	client := dialTestDaemon(t, sock)
	defer func() { _ = client.Close() }()

	var rpcErr *protocol.RPCError
	err := client.Call(context.Background(), protocol.MethodLangList, nil, &struct{}{})
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeUnavailable {
		t.Errorf("v1/lang.list err = %v, want CodeUnavailable", err)
	}
	err = client.Call(context.Background(), protocol.MethodLangSet, map[string]string{}, &struct{}{})
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("v1/lang.set without id err = %v, want CodeInvalidParams", err)
	}
	err = client.Call(context.Background(), protocol.MethodLangSet, map[string]string{"id": "xkb:us"}, &struct{}{})
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeUnavailable {
		t.Errorf("v1/lang.set err = %v, want CodeUnavailable", err)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Errorf("daemon exit = %d, stderr %q", code, stderr.String())
	}
}

func TestLangOrder(t *testing.T) {
	isolateInputSources(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "cfg"))
	file := filepath.Join(home, "cfg", "kaiki", "lang.json")
	run := func(want int, args ...string) string {
		t.Helper()
		var out, errOut bytes.Buffer
		if code := app.RunCLI(context.Background(), append([]string{"lang"}, args...), &out, &errOut); code != want {
			t.Fatalf("lang %v = %d, want %d: %s", args, code, want, errOut.String())
		}
		return out.String() + errOut.String()
	}

	run(0, "order", "--dry-run", "xkb:ru", "xkb:us")
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a dry run wrote the file: %v", err)
	}
	run(0, "order", "xkb:ru", "xkb:us")
	if got := run(0, "order"); !strings.Contains(got, "xkb:ru, xkb:us") {
		t.Errorf("order = %q", got)
	}
	run(1, "order", "ru")
	if got := run(0, "--json", "order"); !strings.Contains(got, `["xkb:ru","xkb:us"]`) {
		t.Errorf("a refused order changed the file: %q", got)
	}
	run(0, "order", "reset")
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("reset left the file: %v", err)
	}
	run(2, "order", "--dry-run")

	// A key of a newer KaikiDE outlives an edit and a reset.
	if err := os.WriteFile(file, []byte(`{"order":["xkb:us"],"future":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"order", "xkb:ru", "xkb:us"}, {"order", "reset"}} {
		run(0, args...)
		if raw, err := os.ReadFile(filepath.Clean(file)); err != nil || !strings.Contains(string(raw), `"future"`) {
			t.Errorf("after %v lang.json = (%s, %v), want the unknown key kept", args, raw, err)
		}
	}
	if got := run(0, "order"); !strings.Contains(got, "Hyprland's layouts") {
		t.Errorf("order after a reset = %q", got)
	}
	// Setting an order is also the way out of a file that does not parse.
	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(0, "order", "xkb:ru", "xkb:us")

	if err := os.WriteFile(file, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := run(1, "list"); !strings.Contains(got, "lang.json") {
		t.Errorf("a broken file was not reported: %q", got)
	}
}
