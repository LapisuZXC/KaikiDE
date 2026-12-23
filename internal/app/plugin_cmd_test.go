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
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
)

const ocrPluginManifest = `{"api": 1, "name": "Japanese OCR", "description": "Screen OCR to clipboard",
 "bar": [{"id": "ocr", "icon": "J", "tooltip": "OCR a region", "run": ["kaiki-ocr", "--region"]},
         {"id": "full", "icon": "F", "run": ["sh", "-c", "grim - | tesseract - -"]}]}`

// pluginPack is a version 2 pack that installs one plugin with two buttons.
func pluginPack(t *testing.T) string {
	t.Helper()
	pack := filepath.Join(t.TempDir(), "kaiki-jp")
	mustWriteAppFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "kaiki-jp", "description": "Japanese tools"}`)
	mustWriteAppFile(t, filepath.Join(pack, "plugins", "jp-ocr", "plugin.json"), ocrPluginManifest)
	return pack
}

func runPluginCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), append([]string{"plugin"}, args...), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// The consent prompt of kaiki pack apply shows every command a bar button
// would run, quoted so that one argument cannot pass for two, before the
// question; answering no installs nothing.
func TestRunCLIPackApplyAsksWithEveryPluginCommand(t *testing.T) {
	pack := pluginPack(t)
	home := isolateThemeHome(t)
	kaikiCfg := filepath.Join(home, ".config", "kaiki")

	code, _, prompt := runPackCLI(t, "n\n", true, "apply", pack)
	if code != 1 {
		t.Fatalf("declined apply: code=%d stderr=%q", code, prompt)
	}
	assertContainsAll(t, "prompt", prompt,
		`Would install plugin jp-ocr "Japanese OCR": Screen OCR to clipboard`,
		`adds bar button ocr "OCR a region" [J], running: kaiki-ocr --region`,
		`adds bar button full [F], running: sh -c "grim - | tesseract - -"`,
		"runs its program as you, with no sandbox",
		"kaiki plugin disable",
		"[y/N]",
	)
	if strings.Index(prompt, "tesseract") > strings.Index(prompt, "[y/N]") {
		t.Errorf("the commands come after the question:\n%s", prompt)
	}
	if _, err := os.Stat(kaikiCfg); !os.IsNotExist(err) {
		t.Fatalf("a declined pack wrote into %s (err=%v)", kaikiCfg, err)
	}

	// Without a terminal there is nobody to agree, so nothing is installed.
	if code, _, stderr := runPackCLI(t, "y\n", false, "apply", pack); code != 2 || !strings.Contains(stderr, "--yes") {
		t.Errorf("no terminal: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(kaikiCfg); !os.IsNotExist(err) {
		t.Fatalf("an unanswered pack wrote into %s (err=%v)", kaikiCfg, err)
	}

	code, out, stderr := runPackCLI(t, "y\n", true, "apply", pack)
	if code != 0 {
		t.Fatalf("accepted apply: code=%d stderr=%q", code, stderr)
	}
	assertContainsAll(t, "report", out, `Installed plugin jp-ocr "Japanese OCR"`, `added bar button ocr "OCR a region" [J], running: kaiki-ocr --region`)
	if _, err := os.Stat(filepath.Join(kaikiCfg, "plugins", "jp-ocr", "plugin.json")); err != nil {
		t.Errorf("the plugin was not installed: %v", err)
	}

	code, out, stderr = runPackCLI(t, "", false, "--json", "apply", "--dry-run", pack)
	var rep struct {
		Plugins []struct {
			Name     string `json:"name"`
			Replaces bool   `json:"replaces"`
			Bar      []struct {
				ID  string   `json:"id"`
				Run []string `json:"run"`
			} `json:"bar"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal([]byte(out), &rep); code != 0 || err != nil || len(rep.Plugins) != 1 {
		t.Fatalf("json plan: code=%d err=%v out=%q stderr=%q", code, err, out, stderr)
	}
	if p := rep.Plugins[0]; p.Name != "jp-ocr" || !p.Replaces || len(p.Bar) != 2 || strings.Join(p.Bar[1].Run, "|") != "sh|-c|grim - | tesseract - -" {
		t.Errorf("json plan plugin = %+v", p)
	}

	// Rollback takes the plugin and its buttons away again.
	var rbOut, rbErr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"deploy", "rollback"}, &rbOut, &rbErr); code != 0 {
		t.Fatalf("rollback: code=%d stderr=%q", code, rbErr.String())
	}
	if _, err := os.Stat(filepath.Join(kaikiCfg, "plugins")); !os.IsNotExist(err) {
		t.Errorf("rollback left the plugin (err=%v)", err)
	}
	if code, out, _ := runPluginCLI(t, "list"); code != 0 || !strings.Contains(out, "No plugins") {
		t.Errorf("list after rollback = (%d, %q)", code, out)
	}
}

func TestRunCLIPackListShowsPlugins(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "extra")
	mustWriteAppFile(t, filepath.Join(repo, "packs", "jp", "pack.json"), `{"version": 2, "name": "kaiki-jp", "description": "Japanese tools"}`)
	mustWriteAppFile(t, filepath.Join(repo, "packs", "jp", "plugins", "jp-ocr", "plugin.json"), ocrPluginManifest)
	isolateThemeHome(t)
	code, out, stderr := runPackCLI(t, "", false, "list", repo)
	if code != 0 || !strings.Contains(out, "jp  Japanese tools [plugins: jp-ocr]") {
		t.Errorf("list = (%d, %q, %q)", code, out, stderr)
	}
}

func installPlugin(t *testing.T, home, name, manifest string) {
	t.Helper()
	mustWriteAppFile(t, filepath.Join(home, ".config", "kaiki", "plugins", name, "plugin.json"), manifest)
}

func TestRunCLIPluginListEnableDisable(t *testing.T) {
	home := isolateThemeHome(t)
	kaikiCfg := filepath.Join(home, ".config", "kaiki")
	barFile := filepath.Join(kaikiCfg, "generated", "waybar-plugins.jsonc")

	if code, out, stderr := runPluginCLI(t, "list"); code != 0 || !strings.Contains(out, "No plugins") {
		t.Fatalf("empty list = (%d, %q, %q)", code, out, stderr)
	}
	if _, err := os.Stat(kaikiCfg); !os.IsNotExist(err) {
		t.Errorf("list wrote into %s (err=%v)", kaikiCfg, err)
	}

	installPlugin(t, home, "jp-ocr", ocrPluginManifest)
	installPlugin(t, home, "newer", `{"api": 9, "name": "n"}`)
	mustWriteAppFile(t, filepath.Join(home, ".config", "waybar", "config.jsonc"), `{"modules-right": ["clock"]}`)

	code, out, stderr := runPluginCLI(t, "list")
	if code != 0 {
		t.Fatalf("list: code=%d stderr=%q", code, stderr)
	}
	assertContainsAll(t, "list", out,
		"jp-ocr  enabled   Japanese OCR: Screen OCR to clipboard",
		`bar button ocr "OCR a region" [J]: kaiki-ocr --region`,
		`bar button full [F]: sh -c "grim - | tesseract - -"`,
		"newer   invalid   cannot be loaded: needs api 9",
		"does not show plugin buttons",
	)

	if code, _, stderr := runPluginCLI(t, "disable", "--dry-run", "jp-ocr"); code != 0 {
		t.Fatalf("disable --dry-run: code=%d stderr=%q", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(kaikiCfg, "plugins.json")); !os.IsNotExist(err) {
		t.Errorf("--dry-run wrote plugins.json (err=%v)", err)
	}

	if code, _, stderr := runPluginCLI(t, "enable", "jp-ocr"); code != 0 {
		t.Fatalf("enable: code=%d stderr=%q", code, stderr)
	}
	if bar, _ := os.ReadFile(barFile); !strings.Contains(string(bar), "kaiki plugin run jp-ocr ocr") { //nolint:gosec // test-owned temp path
		t.Errorf("bar file after enable:\n%s", bar)
	}
	if code, out, stderr := runPluginCLI(t, "disable", "jp-ocr"); code != 0 || !strings.Contains(out, "jp-ocr is disabled") {
		t.Fatalf("disable = (%d, %q, %q)", code, out, stderr)
	}
	if bar, _ := os.ReadFile(barFile); strings.Contains(string(bar), "jp-ocr") { //nolint:gosec // test-owned temp path
		t.Errorf("bar file after disable:\n%s", bar)
	}
	var listing struct {
		Plugins []struct {
			Name  string `json:"name"`
			State string `json:"state"`
		} `json:"plugins"`
		Bar string `json:"bar"`
	}
	code, out, _ = runPluginCLI(t, "--json", "list")
	if err := json.Unmarshal([]byte(out), &listing); code != 0 || err != nil || len(listing.Plugins) != 2 ||
		listing.Plugins[0].State != "disabled" || listing.Plugins[1].State != "invalid" || listing.Bar != "not-included" {
		t.Errorf("json list = (%d, %v, %+v)", code, err, listing)
	}

	for _, args := range [][]string{{"enable", "missing"}, {"enable", "../jp-ocr"}, {"enable"}, {"bogus"}, {"disable", "a", "b"}} {
		if code, _, stderr := runPluginCLI(t, args...); code != 2 || stderr == "" {
			t.Errorf("%v = (%d, %q), want exit 2 with a reason", args, code, stderr)
		}
	}
}

// A click runs the program of the manifest as an argument list: no shell
// splits or expands what the plugin wrote, and the program's exit code and
// output come back.
func TestRunCLIPluginRunStartsTheProgramWithoutAShell(t *testing.T) {
	home := isolateThemeHome(t)
	out := t.TempDir()
	odd := filepath.Join(out, "a b; touch pwned $HOME")
	manifest, err := json.Marshal(map[string]any{"api": 1, "name": "T", "bar": []map[string]any{
		{"id": "touch", "icon": "t", "run": []string{"touch", odd}},
		{"id": "fail", "icon": "f", "run": []string{"sh", "-c", "echo out; echo err >&2; exit 7"}},
		{"id": "gone", "icon": "g", "run": []string{"kaiki-no-such-program"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	installPlugin(t, home, "t", string(manifest))
	installPlugin(t, home, "off", string(manifest))
	installPlugin(t, home, "bad", `{"api": 1, "name": "T", "bar": [{"id": "touch", "icon": "t", "run": ["touch", "a\nb"]}]}`)
	if code, _, stderr := runPluginCLI(t, "disable", "off"); code != 0 {
		t.Fatalf("disable: %d %q", code, stderr)
	}

	if code, _, stderr := runPluginCLI(t, "run", "t", "touch"); code != 0 {
		t.Fatalf("run: code=%d stderr=%q", code, stderr)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 1 || entries[0].Name() != "a b; touch pwned $HOME" {
		t.Errorf("the argument was split or expanded: %v", entries)
	}

	if code, stdout, stderr := runPluginCLI(t, "run", "t", "fail"); code != 7 || stdout != "out\n" || !strings.Contains(stderr, "err\n") {
		t.Errorf("failing program = (%d, %q, %q)", code, stdout, stderr)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"run", "t", "gone"}, 1, "kaiki-no-such-program"},
		{[]string{"run", "off", "touch"}, 1, "disabled"},
		{[]string{"run", "bad", "touch"}, 1, "invalid"},
		{[]string{"run", "t", "nope"}, 2, "no bar button"},
		{[]string{"run", "missing", "touch"}, 2, "no such plugin"},
		{[]string{"run", "../t", "touch"}, 2, "no such plugin"},
		{[]string{"run", "t"}, 2, "Usage"},
		{[]string{"run", "t", "touch", "extra"}, 2, "Usage"},
	} {
		if code, _, stderr := runPluginCLI(t, tc.args...); code != tc.code || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v = (%d, %q), want exit %d mentioning %q", tc.args, code, stderr, tc.code, tc.want)
		}
	}
	if entries, _ := os.ReadDir(out); len(entries) != 1 {
		t.Errorf("a refused run started a program: %v", entries)
	}
}

// kaikid writes the bar file when it starts, so the include in the bar config
// finds it, and serves the validated list the shell will build tabs from.
func TestDaemonServesPluginsList(t *testing.T) {
	home := isolateThemeHome(t)
	installPlugin(t, home, "jp-ocr", ocrPluginManifest)
	installPlugin(t, home, "broken", `{"api": 1}`)
	sock := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "kaiki.sock")
	cancel, done := startTestDaemon(t, sock)
	defer func() {
		cancel()
		<-done
	}()

	client, err := ipc.Dial(context.Background(), sock)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	var listing struct {
		Plugins []struct {
			Name     string `json:"name"`
			State    string `json:"state"`
			Dir      string `json:"dir"`
			Manifest string `json:"manifest"`
			Error    string `json:"error"`
			Bar      []struct {
				ID string `json:"id"`
			} `json:"bar"`
		} `json:"plugins"`
		Bar string `json:"bar"`
	}
	if err := client.Call(context.Background(), "v1/plugins.list", nil, &listing); err != nil {
		t.Fatalf("v1/plugins.list: %v", err)
	}
	if len(listing.Plugins) != 2 || listing.Bar != "no-config" {
		t.Fatalf("listing = %+v", listing)
	}
	dir := filepath.Join(home, ".config", "kaiki", "plugins", "jp-ocr")
	broken, ocr := listing.Plugins[0], listing.Plugins[1]
	if ocr.Name != "jp-ocr" || ocr.State != "enabled" || ocr.Dir != dir || ocr.Manifest != filepath.Join(dir, "plugin.json") || len(ocr.Bar) != 2 {
		t.Errorf("jp-ocr = %+v", ocr)
	}
	if broken.State != "invalid" || broken.Error == "" || len(broken.Bar) != 0 {
		t.Errorf("broken = %+v", broken)
	}
	bar, err := os.ReadFile(filepath.Join(home, ".config", "kaiki", "generated", "waybar-plugins.jsonc")) //nolint:gosec // test-owned temp path
	if err != nil || !strings.Contains(string(bar), "kaiki plugin run jp-ocr ocr") || strings.Contains(string(bar), "broken") {
		t.Errorf("bar file written at start = (%q, %v)", bar, err)
	}
}
