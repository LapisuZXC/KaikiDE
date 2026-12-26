package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type pluginsGot struct {
	Plugins []struct {
		Name    string         `json:"name"`
		State   string         `json:"state"`
		Values  map[string]any `json:"values"`
		Changed []string       `json:"changed"`
	} `json:"plugins"`
}

func TestDaemonSwitchesAPluginAndChangesItsSettings(t *testing.T) {
	cfg := livePlugin(t, "exec sleep 60")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	sock := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "kaiki.sock")
	cancel, done := startTestDaemon(t, sock)
	t.Cleanup(func() { cancel(); <-done })
	client, err := ipc.Dial(context.Background(), sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()

	var got pluginsGot
	mustCall(t, client, protocol.MethodPluginsSet, map[string]any{"name": "ocr", "values": map[string]any{"language": "eng"}}, &got)
	if p := got.Plugins[0]; p.Values["language"] != "eng" || !slices.Equal(p.Changed, []string{"language"}) || p.State != "enabled" {
		t.Errorf("after a change: %+v", p)
	}
	got = pluginsGot{}
	mustCall(t, client, protocol.MethodPluginsSet, map[string]any{"name": "ocr", "enabled": false, "values": map[string]any{"language": nil}}, &got)
	if p := got.Plugins[0]; p.Values["language"] != "jpn" || len(p.Changed) != 0 || p.State != "disabled" {
		t.Errorf("after off and a reset: %+v", p)
	}
	bar, _ := os.ReadFile(filepath.Join(cfg, "generated", "waybar-plugins.jsonc")) //nolint:gosec // G304: the test's own file.
	if strings.Contains(string(bar), "stream") {
		t.Errorf("the cell of an off plugin stays on the bar:\n%s", bar)
	}

	wantRPCCode(t, client, protocol.MethodPluginsSet, map[string]any{"name": "ocr"}, protocol.CodeInvalidParams)
	wantRPCCode(t, client, protocol.MethodPluginsSet, map[string]any{"name": "nope", "enabled": true}, protocol.CodeNotFound)
	wantRPCCode(t, client, protocol.MethodPluginsSet, map[string]any{"name": "ocr", "values": map[string]any{"language": "fra"}}, protocol.CodeInvalidParams)
}

func TestRunCLIPluginSettingsSetAndReset(t *testing.T) {
	cfg := livePlugin(t, "exec sleep 60")
	file := filepath.Join(cfg, "plugin-settings", "ocr.json")

	code, out, _ := runPluginCLI(t, "set", "--dry-run", "ocr", "language=eng")
	if _, err := os.Stat(file); code != 0 || !strings.HasPrefix(out, "Dry-run: ocr language = eng") || err == nil {
		t.Errorf("dry run: %d %q, file %v", code, out, err)
	}
	if code, _, stderr := runPluginCLI(t, "set", "ocr", "language=fra"); code != 1 || !strings.Contains(stderr, "jpn, eng") {
		t.Errorf("a wrong value: %d %q", code, stderr)
	}
	if code, _, stderr := runPluginCLI(t, "set", "ocr", "language=eng"); code != 0 {
		t.Fatalf("set: %s", stderr)
	}
	if _, out, _ := runPluginCLI(t, "settings", "ocr"); !strings.Contains(out, "language = eng (default jpn)") {
		t.Errorf("settings = %q", out)
	}
	if _, out, _ := runPluginCLI(t, "--json", "settings", "ocr"); strings.Join(strings.Fields(out), "") != `{"language":"eng"}` {
		t.Errorf("json = %q", out)
	}
	if code, _, _ := runPluginCLI(t, "reset", "ocr"); code != 0 {
		t.Error("reset failed")
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("a reset leaves the file")
	}
	mustWriteAppFile(t, file, `{"language": `)
	if code, _, _ := runPluginCLI(t, "set", "ocr", "language=eng"); code != 1 {
		t.Error("a change writes over a file that cannot be read")
	}
	if code, _, stderr := runPluginCLI(t, "reset", "ocr"); code != 0 {
		t.Errorf("a reset does not repair the file: %s", stderr)
	}
}

// What runs all the time is said first and in its own words.
func TestRunCLIPackApplyNamesTheLiveProgramAndTheSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(os.Getenv("HOME"), ".config"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(os.Getenv("HOME"), ".local", "state"))
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	pack := filepath.Join(t.TempDir(), "jp")
	mustWriteAppFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "jp"}`)
	mustWriteAppFile(t, filepath.Join(pack, "plugins", "ocr", "plugin.json"), `{"api": 2, "name": "OCR",
 "bar": [{"id": "last", "icon": "X", "stream": ["feed", "a b"], "run": ["ocr", "--region"]}],
 "settings": [{"key": "v", "type": "switch", "title": "Vertical text", "default": false},
  {"key": "cmd", "type": "text", "title": "Command", "default": "rm -rf x"},
  {"key": "l", "type": "choice", "title": "Lang", "default": "jpn", "options": [{"value": "jpn", "title": "J"}, {"value": "e n", "title": "E"}]}]}`)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"pack", "apply", "--dry-run", pack}, &stdout, &stderr); code != 0 {
		t.Fatalf("code %d: %s", code, stderr.String())
	}
	for _, want := range []string{
		`adds live bar cell last [X], running: feed "a b"`, `adds a click on last, running: ocr --region`,
		`adds setting v "Vertical text" = false`, `adds setting cmd "Command" = "rm -rf x"`, `adds setting l "Lang" = jpn, one of: jpn "e n"`, "all the time the bar is up",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("no %q in\n%s", want, stdout.String())
		}
	}
	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"pack", "apply", "--yes", pack}, &stdout, &stderr); code != 0 {
		t.Fatalf("code %d: %s", code, stderr.String())
	}
	stdout.Reset()
	_ = app.RunCLI(context.Background(), []string{"pack", "--json", "list"}, &stdout, &stderr)
	if !strings.Contains(strings.Join(strings.Fields(stdout.String()), ""), `"plugins":["ocr"]`) {
		t.Errorf("pack list does not name the plugin:\n%s", stdout.String())
	}
}
