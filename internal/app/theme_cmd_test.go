package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/diag"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestRunCLIThemeListValidateAndCurrent(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp+"/config")
	t.Setenv("XDG_CACHE_HOME", tmp+"/cache")
	t.Setenv("XDG_STATE_HOME", tmp+"/state")
	t.Setenv("XDG_DATA_HOME", tmp+"/data")
	t.Setenv("XDG_RUNTIME_DIR", tmp+"/run")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	addBaseThemes(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "--json", "list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("theme list code=%d err=%q", code, stderr.String())
	}
	var list []theme.Summary
	if err := json.Unmarshal(stdout.Bytes(), &list); err != nil || len(list) != 3 {
		t.Fatalf("theme list = (%+v, %v), want 3", list, err)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"theme", "--json", "current"}, &stdout, &stderr); code != 0 {
		t.Fatalf("theme current code=%d err=%q", code, stderr.String())
	}
	var cur theme.ResolvedTheme
	if err := json.Unmarshal(stdout.Bytes(), &cur); err != nil || cur.ID != "kage" {
		t.Errorf("theme current = (%+v, %v), want kage", cur, err)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"theme", "validate"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "[ OK ] yomi") {
		t.Errorf("theme validate code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
}

func TestRunCLIThemeListAndValidateShowABrokenTheme(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp+"/config")
	t.Setenv("XDG_STATE_HOME", tmp+"/state")
	t.Setenv("XDG_DATA_HOME", tmp+"/data")
	t.Setenv("XDG_RUNTIME_DIR", tmp+"/run")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	addBaseThemes(t)
	dir := filepath.Join(tmp, "config", "kaiki", "themes")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "wip.json"), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("theme list code=%d err=%q", code, stderr.String())
	}
	for _, want := range []string{"* kage", "broken: invalid theme definition: parse wip.json"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("theme list = %q, want %q", stdout.String(), want)
		}
	}
	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"theme", "validate"}, &stdout, &stderr); code != 1 || !strings.Contains(stdout.String(), "[ OK ] yomi") || !strings.Contains(stdout.String(), "[FAIL] wip") {
		t.Errorf("theme validate code=%d out=%q, want 1 with yomi OK and wip FAIL", code, stdout.String())
	}
}

func TestRunCLIThemeSwitchFlagOrdersAndDiagValidate(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp+"/config")
	t.Setenv("XDG_CACHE_HOME", tmp+"/cache")
	t.Setenv("XDG_STATE_HOME", tmp+"/state")
	t.Setenv("XDG_DATA_HOME", tmp+"/data")
	t.Setenv("XDG_RUNTIME_DIR", tmp+"/run")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	addBaseThemes(t)

	for _, args := range [][]string{
		{"theme", "--json", "switch", "--dry-run", "yomi"},
		{"theme", "--json", "switch", "yomi", "--dry-run", "--no-notify"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 {
			t.Fatalf("RunCLI(%v) code=%d err=%q", args, code, stderr.String())
		}
		var rep theme.ApplyReport
		if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || !rep.DryRun || rep.ThemeID != "yomi" {
			t.Errorf("RunCLI(%v) report = (%+v, %v)", args, rep, err)
		}
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"diag", "--json", "validate"}, &stdout, &stderr); code != 0 {
		t.Fatalf("diag validate code=%d err=%q", code, stderr.String())
	}
	var valRep diag.ValidateReport
	if err := json.Unmarshal(stdout.Bytes(), &valRep); err != nil || !valRep.OK {
		t.Errorf("diag validate report = (%+v, %v)", valRep, err)
	}
}

func TestRunCLIThemeRejectsBadArgs(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"theme", "unknown"},
		{"theme", "list", "extra"},
		{"theme", "current", "extra"},
		{"theme", "validate", "a", "b"},
		{"theme", "switch", "a", "b"},
		{"theme", "switch", "--unknown-flag"},
		{"theme", "wallpaper", "a", "b"},
		{"theme", "wallpaper", "--unknown-flag"},
		{"theme", "delete"},
		{"theme", "delete", "a", "b"},
		{"theme", "delete", "--unknown-flag"},
		{"diag", "validate", "extra"},
	} {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 2 {
			t.Errorf("RunCLI(%v) code = %d, want 2 (stderr=%q)", args, code, stderr.String())
		}
	}
}

func TestRunCLIThemeDeleteDryRunAndExecute(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp+"/config")
	t.Setenv("XDG_CACHE_HOME", tmp+"/cache")
	t.Setenv("XDG_STATE_HOME", tmp+"/state")
	t.Setenv("XDG_DATA_HOME", tmp+"/data")
	t.Setenv("XDG_RUNTIME_DIR", tmp+"/run")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")

	svc := theme.New(theme.Deps{
		HomeDir:   tmp,
		ConfigDir: tmp + "/config",
		CacheDir:  tmp + "/cache/kaiki",
		DataDir:   tmp + "/data/kaiki",
		StateFile: tmp + "/state/kaiki/state.json",
	})
	if err := svc.SaveState(theme.State{Theme: "legacy-cli"}); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "--json", "delete", "legacy-cli", "--dry-run"}, &stdout, &stderr); code != 0 {
		t.Fatalf("dry-run delete code=%d err=%q", code, stderr.String())
	}
	var dry theme.DeleteReport
	if err := json.Unmarshal(stdout.Bytes(), &dry); err != nil || !dry.DryRun || !dry.CleanedState {
		t.Fatalf("dry-run report = (%+v, %v)", dry, err)
	}

	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"theme", "--json", "delete", "legacy-cli", "--yes"}, &stdout, &stderr); code != 0 {
		t.Fatalf("delete code=%d err=%q", code, stderr.String())
	}
	var rep theme.DeleteReport
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil || rep.DryRun || !rep.CleanedState {
		t.Fatalf("delete report = (%+v, %v)", rep, err)
	}
}

// themeBaseRepo makes a git repository laid out like a theme repository: one
// directory per bundle, here a wallpaper pack for the built-in yomi.
func themeBaseRepo(t *testing.T) string {
	t.Helper()
	// makepkg's check() runs the tests in a clean chroot without git.
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := filepath.Join(t.TempDir(), "kaiki-theme-base")
	wp := filepath.Join(repo, "kage", "wallpapers")
	if err := os.MkdirAll(wp, 0o750); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		filepath.Join(repo, "README.md"):         "theme repo\n",
		filepath.Join(repo, "kage", "pack.json"): `{"theme": "kage", "default": "katana.png"}`,
		filepath.Join(wp, "katana.png"):          "png",
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-qm", "init"},
	} {
		//nolint:gosec // G204: fixed git binary and test-owned arguments.
		cmd := exec.CommandContext(context.Background(), "git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return repo
}

func isolateThemeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, ".local", "state"))
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "")
	return home
}

// A theme repository is imported by its URL, as HyDE imports its theme
// galleries: every bundle directory in it is installed.
func TestRunCLIThemeImportFromGitURL(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	repo := themeBaseRepo(t)
	home := isolateThemeHome(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "import", "file://" + repo}, &stdout, &stderr); code != 0 {
		t.Fatalf("import: code=%d stderr=%q", code, stderr.String())
	}
	want := filepath.Join(home, ".local", "share", "kaiki", "wallpapers", "kage", "katana.png")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("pack wallpaper not installed: %v", err)
	}
	if out := stdout.String(); !strings.Contains(out, "wallpaper pack for kage") || !strings.Contains(out, "katana.png") {
		t.Errorf("output does not report the pack and its default:\n%s", out)
	}
}

// A local checkout of the same repository imports the same way.
func TestRunCLIThemeImportFromCheckoutDir(t *testing.T) {
	repo := themeBaseRepo(t)
	isolateThemeHome(t)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "import", "--dry-run", repo}, &stdout, &stderr); code != 0 {
		t.Fatalf("import: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Dry-run import wallpaper pack for kage") {
		t.Errorf("unexpected output:\n%s", stdout.String())
	}
}

// One theme the user has in their own version must not keep the rest of a
// repository out, and the exit code still says that something is missing.
func TestRunCLIThemeImportGoesOnAfterAConflict(t *testing.T) {
	home := isolateThemeHome(t)
	repo := t.TempDir()
	for id, label := range map[string]string{"aaa": "Theirs", "bbb": "New"} {
		if err := os.MkdirAll(filepath.Join(repo, id), 0o750); err != nil {
			t.Fatal(err)
		}
		body := `{"id": "` + id + `", "extends": "kage", "label": "` + label + `"}`
		if err := os.WriteFile(filepath.Join(repo, id, "theme.json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	themes := filepath.Join(home, ".config", "kaiki", "themes")
	if err := os.MkdirAll(themes, 0o750); err != nil {
		t.Fatal(err)
	}
	mine := `{"id": "aaa", "extends": "kage", "label": "Mine"}`
	if err := os.WriteFile(filepath.Join(themes, "aaa.json"), []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"theme", "--json", "import", repo}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), `theme "aaa" already exists`) {
		t.Errorf("code = %d, stderr = %q; want 1 and the theme that was refused", code, stderr.String())
	}
	var reports []struct {
		ThemeID string `json:"theme_id"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &reports); err != nil || len(reports) != 1 || reports[0].ThemeID != "bbb" {
		t.Errorf("reports = %+v (%v), want a list with bbb:\n%s", reports, err, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(themes, "bbb.json")); err != nil {
		t.Errorf("the theme after the conflict was not installed: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(themes, "aaa.json")); err != nil || string(got) != mine { //nolint:gosec // test-owned temp path
		t.Errorf("the user's theme changed: %q, %v", got, err)
	}
}

func TestRunCLIThemeImportBadGitURL(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	isolateThemeHome(t)
	var stdout, stderr bytes.Buffer
	missing := "file://" + filepath.Join(t.TempDir(), "missing")
	if code := app.RunCLI(context.Background(), []string{"theme", "import", missing}, &stdout, &stderr); code != 1 {
		t.Fatalf("code=%d, want 1 (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "clone") {
		t.Errorf("stderr does not say the clone failed: %q", stderr.String())
	}
}

// The switch says where it kept a config it replaced, so the user can find it.
func TestRunCLIThemeSwitchReportsKeptUserConfig(t *testing.T) {
	home := isolateThemeHome(t)
	addBaseThemes(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "starship"), []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // test stub must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	starship := filepath.Join(home, ".config", "starship.toml")
	if err := os.MkdirAll(filepath.Dir(starship), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(starship, []byte("format = \"$all\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "switch", "yomi"}, &stdout, &stderr); code != 0 {
		t.Fatalf("switch: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Kept your previous "+starship+" as "+starship+".kaiki-backup") {
		t.Errorf("output does not name the kept config:\n%s", stdout.String())
	}
}

// An opt-in target that was never switched on says so, so the user knows it
// is a setting and not a missing app.
func TestRunCLIThemeSwitchNamesTargetsThatAreOff(t *testing.T) {
	isolateThemeHome(t)
	addBaseThemes(t)
	t.Setenv("PATH", t.TempDir()) // no app is installed, whatever the host has

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "switch", "--dry-run", "yomi"}, &stdout, &stderr); code != 0 {
		t.Fatalf("switch: code=%d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{
		"  [skipped] obsidian     (off in targets.json)\n",
		"  [skipped] telegram     (off in targets.json)\n",
		"  [skipped] chromium     (off in targets.json)\n",
		"  [skipped] firefox      (0ms)\n",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, stdout.String())
		}
	}
}

// Without kaikid nobody else re-renders the app configs, which would keep the
// colors of the deleted copy.
func TestRunCLIThemeDeleteOfAUserCopyAppliesTheBuiltin(t *testing.T) {
	home := isolateThemeHome(t)
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "starship"), []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // test stub must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	dir := filepath.Join(home, ".config", "kaiki", "themes")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kage.json"), []byte(`{"label":"Mine","colors":{"bg0":"#11131a","accent1":"#5ce1e6"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	starship := filepath.Join(home, ".config", "starship.toml")
	run := func(args ...string) string {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), args, &stdout, &stderr); code != 0 {
			t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
		}
		return stdout.String()
	}
	run("theme", "switch", "kage")
	if raw, err := os.ReadFile(starship); err != nil || !strings.Contains(string(raw), "#5ce1e6") { //nolint:gosec // test-owned temp path
		t.Fatalf("starship.toml lacks the copy's accent (err %v)", err)
	}
	if out := run("theme", "delete", "kage", "--yes"); !strings.Contains(out, "The built-in theme kage is in effect again") {
		t.Errorf("delete output = %q", out)
	}
	if raw, err := os.ReadFile(starship); err != nil || strings.Contains(string(raw), "#5ce1e6") { //nolint:gosec // test-owned temp path
		t.Errorf("starship.toml still has the deleted copy's accent (err %v)", err)
	}
}

// The bar and the keybinds run the command form: through kaikid the change
// waits for a running switch, and the shell hears of it.
func TestRunCLIThemeWallpaperGoesThroughDaemon(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	walls := filepath.Join(filepath.Dir(filepath.Dir(cfgDir)), "data", "kaiki", "wallpapers", "kage")
	for _, name := range []string{"a.png", "b.png"} {
		mustWriteAppFile(t, filepath.Join(walls, name), "png")
	}
	mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": "kage", "no_notify": true}, nil)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicTheme)

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "--json", "wallpaper", "next", "--no-notify"}, &stdout, &stderr); code != 0 {
		t.Fatalf("wallpaper next: code=%d stderr=%q", code, stderr.String())
	}
	var res theme.WallpaperResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil || res.ThemeID != "kage" || res.Name != "b.png" || res.Total != 2 {
		t.Errorf("result = %+v (%v), want kage's b.png of 2", res, err)
	}
	assertNextEvent(t, sub, protocol.TopicTheme, "wallpaper")
}

// The fonts are saved although a target failed, so open panels must follow.
func TestDaemonFontsSetAnnouncesSavedFontsWhenATargetFails(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": "kage", "no_notify": true}, nil)
	mustWriteAppFile(t, filepath.Join(cfgDir, "targets.json"), `{"builtin":{"btop":false}}`)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicTheme)

	err := client.Call(context.Background(), protocol.MethodThemeFontsSet, map[string]any{"ui": "Inter"}, nil)
	if err == nil || !strings.Contains(err.Error(), "saved, but ") {
		t.Errorf("err = %v, want it to say the fonts are saved", err)
	}
	assertNextEvent(t, sub, protocol.TopicTheme, "fonts_updated")
}

// Without a direction the command tells, and changes nothing.
func TestRunCLIThemeWallpaperAloneShowsTheCurrentOne(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	walls := filepath.Join(filepath.Dir(filepath.Dir(cfgDir)), "data", "kaiki", "wallpapers", "kage")
	for _, name := range []string{"a.png", "b.png"} {
		mustWriteAppFile(t, filepath.Join(walls, name), "png")
	}
	mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": "kage", "no_notify": true}, nil)
	for range 2 {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), []string{"theme", "wallpaper"}, &stdout, &stderr); code != 0 || stdout.String() != "kage: a.png (1/2)\n" {
			t.Fatalf("wallpaper: code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
		}
	}
}
