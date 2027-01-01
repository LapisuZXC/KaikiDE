package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type uiEnv struct {
	svc    *theme.Service
	hypr   *fakeHypr
	cfgDir string
	uiFile string
}

// newUIEnv builds a service over an empty home with Hyprland, hyprlock and
// rofi "installed" and two cursor themes: one of the user's, one of the system's.
func newUIEnv(t *testing.T) uiEnv {
	t.Helper()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	sysIcons := filepath.Join(home, "sys-icons")
	for _, dir := range []string{
		filepath.Join(cfgDir, "kaiki"),
		filepath.Join(home, ".local", "share", "icons", "UserCursor", "cursors"),
		filepath.Join(sysIcons, "Bibata-Modern-Classic", "cursors"),
		filepath.Join(sysIcons, "Papirus-Dark", "16x16"),
	} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	hypr := &fakeHypr{}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		ConfigDir:      cfgDir,
		CacheDir:       filepath.Join(home, ".cache", "kaiki"),
		DataDir:        filepath.Join(home, ".local", "share", "kaiki"),
		SystemIconsDir: sysIcons,
		WaylandDisplay: "wayland-test",
		Hypr:           hypr,
		Runner:         &fakeRunner{},
		Signaler:       &fakeSignaler{},
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
	if _, err := svc.Apply(context.Background(), "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply kage: %v", err)
	}
	return uiEnv{svc: svc, hypr: hypr, cfgDir: cfgDir, uiFile: filepath.Join(cfgDir, "kaiki", "ui.json")}
}

func intPtr(v int) *int { return &v }

func floatPtr(v float64) *float64 { return &v }

// The acceptance of the settings hub: radius 8 on kage shows in Hyprland and
// hyprlock, and is still there after a switch to another theme and back.
func TestUIOverrideReachesTargetsAndSurvivesThemeSwitch(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	ctx := context.Background()

	st, err := env.svc.ApplyUI(ctx, "", theme.UIOverride{Radius: intPtr(8), Cursor: "UserCursor", CursorSize: intPtr(32)}, theme.UIReset{})
	if err != nil {
		t.Fatalf("ApplyUI: %v", err)
	}
	if st.ThemeID != "kage" || st.Values.Radius != 8 || st.Defaults.Radius != 14 || st.Values.BorderWidth != 1 {
		t.Errorf("status = %+v, want kage with radius 8 over a default of 14 and the border untouched", st)
	}
	if !slices.Equal(st.Overridden, []string{"radius", "cursor", "cursor_size"}) {
		t.Errorf("overridden = %v", st.Overridden)
	}
	hyprLua := filepath.Join(env.cfgDir, "hypr", "theme.lua")
	hyprlock := filepath.Join(env.cfgDir, "hypr", "hyprlock.conf")
	rofi := filepath.Join(env.cfgDir, "rofi", "theme.rasi")
	assertContains := func(path, want string) {
		t.Helper()
		if got := readFileStr(t, path); !strings.Contains(got, want) {
			t.Errorf("%s lacks %q:\n%s", filepath.Base(path), want, got)
		}
	}
	assertContains(hyprLua, "rounding = 8,")
	assertContains(hyprLua, `cursor = "UserCursor"`)
	assertContains(hyprLua, `cursor_size = "32"`)
	assertContains(hyprlock, "rounding = 8")
	assertContains(rofi, "ui-radius: 8px;")
	assertContains(filepath.Join(env.cfgDir, "gtk-3.0", "settings.ini"), "gtk-cursor-theme-name=UserCursor")
	if env.hypr.cursor != "UserCursor" || env.hypr.curSize != 32 {
		t.Errorf("live cursor = %q %d, want UserCursor 32", env.hypr.cursor, env.hypr.curSize)
	}

	if _, err := env.svc.Apply(ctx, "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply yomi: %v", err)
	}
	if got := readFileStr(t, hyprLua); strings.Contains(got, "rounding = 8,") || strings.Contains(got, "UserCursor") {
		t.Errorf("kage's override leaked into yomi:\n%s", got)
	}
	if _, err := env.svc.Apply(ctx, "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply kage again: %v", err)
	}
	assertContains(hyprLua, "rounding = 8,")
	assertContains(hyprlock, "rounding = 8")
	if resolved, err := env.svc.Load("kage"); err != nil || resolved.UI.Radius != 8 || resolved.Cursor != "UserCursor" || resolved.CursorSize != 32 {
		t.Errorf("Load(kage) = (%+v %q %d, %v), want the override applied", resolved.UI, resolved.Cursor, resolved.CursorSize, err)
	}
}

// One field per request: a second patch keeps the first, a value that is the
// theme's own drops the field, and an empty entry leaves the file.
func TestUIPatchesMergeAndDefaultsAreNotStored(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	ctx := context.Background()

	// The theme's own values: nothing to save.
	if _, err := env.svc.ApplyUI(ctx, "", theme.UIOverride{Radius: intPtr(14), Layout: "glass"}, theme.UIReset{}); err != nil {
		t.Fatalf("ApplyUI defaults: %v", err)
	}
	if _, err := os.Stat(env.uiFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a patch that changes nothing wrote ui.json (stat err = %v)", err)
	}

	mustApply := func(patch theme.UIOverride, reset theme.UIReset) theme.UIStatus {
		t.Helper()
		st, err := env.svc.ApplyUI(ctx, "", patch, reset)
		if err != nil {
			t.Fatalf("ApplyUI(%+v, %+v): %v", patch, reset, err)
		}
		return st
	}
	mustApply(theme.UIOverride{Radius: intPtr(8)}, theme.UIReset{})
	mustApply(theme.UIOverride{BorderWidth: intPtr(3)}, theme.UIReset{})
	mustApply(theme.UIOverride{GlowIntensity: floatPtr(0.5)}, theme.UIReset{})
	st := mustApply(theme.UIOverride{Layout: "shrine"}, theme.UIReset{})
	if st.Values.Radius != 8 || st.Values.BorderWidth != 3 || st.Values.GlowIntensity != 0.5 || st.Values.Layout != "shrine" {
		t.Errorf("after four patches values = %+v", st.Values)
	}
	// Another theme's entry is its own.
	if _, err := env.svc.ApplyUI(ctx, "yomi", theme.UIOverride{Radius: intPtr(2)}, theme.UIReset{}); err != nil {
		t.Fatalf("ApplyUI yomi: %v", err)
	}
	if got := readFileStr(t, filepath.Join(env.cfgDir, "hypr", "theme.lua")); !strings.Contains(got, "rounding = 8,") {
		t.Errorf("a change to an inactive theme re-rendered the active one:\n%s", got)
	}

	st = mustApply(theme.UIOverride{Radius: intPtr(14)}, theme.UIReset{})
	if st.Values.Radius != 14 || slices.Contains(st.Overridden, "radius") || !slices.Contains(st.Overridden, "layout") {
		t.Errorf("radius set to the theme's own: values %+v overridden %v", st.Values, st.Overridden)
	}
	st = mustApply(theme.UIOverride{}, theme.UIReset{Fields: []string{"border_width", "glow_intensity"}})
	if st.Values.BorderWidth != 1 || st.Values.GlowIntensity != 0.16 || !slices.Equal(st.Overridden, []string{"layout"}) {
		t.Errorf("after resetting two rows: values %+v overridden %v", st.Values, st.Overridden)
	}
	st = mustApply(theme.UIOverride{}, theme.UIReset{Theme: true})
	if len(st.Overridden) != 0 || st.Values != st.Defaults {
		t.Errorf("after reset: %+v", st)
	}
	raw := readFileStr(t, env.uiFile)
	if strings.Contains(raw, "kage") || !strings.Contains(raw, `"yomi"`) {
		t.Errorf("ui.json after resetting kage:\n%s", raw)
	}
}

func TestUIRejectsBadValuesBeforeWriting(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	ctx := context.Background()

	for name, tc := range map[string]struct {
		patch theme.UIOverride
		reset theme.UIReset
	}{
		"radius above range":  {patch: theme.UIOverride{Radius: intPtr(49)}},
		"negative border":     {patch: theme.UIOverride{BorderWidth: intPtr(-1)}},
		"glow above one":      {patch: theme.UIOverride{GlowIntensity: floatPtr(1.5)}},
		"unknown layout":      {patch: theme.UIOverride{Layout: "bento"}},
		"cursor size too big": {patch: theme.UIOverride{CursorSize: intPtr(500)}},
		"cursor not there":    {patch: theme.UIOverride{Cursor: "NoSuchCursor"}},
		"cursor path":         {patch: theme.UIOverride{Cursor: "../UserCursor"}},
		"unknown reset field": {reset: theme.UIReset{Fields: []string{"colour"}}},
		// The valid half of a request must not land when the other half is refused.
		"good radius, bad layout": {patch: theme.UIOverride{Radius: intPtr(8), Layout: "bento"}},
	} {
		if _, err := env.svc.ApplyUI(ctx, "", tc.patch, tc.reset); !errors.Is(err, theme.ErrInvalidUI) {
			t.Errorf("%s: err = %v, want ErrInvalidUI", name, err)
		}
	}
	if _, err := os.Stat(env.uiFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused patch wrote ui.json (stat err = %v)", err)
	}
	if _, err := env.svc.ApplyUI(ctx, "no-such-theme", theme.UIOverride{Radius: intPtr(8)}, theme.UIReset{}); !errors.Is(err, theme.ErrNotFound) {
		t.Errorf("unknown theme: err = %v, want ErrNotFound", err)
	}
}

// ui.json holds the entries of every theme: a file that does not parse, or
// holds a value out of range, is an error and stays as the user left it.
func TestBrokenUIStoreIsAnErrorAndIsNotOverwritten(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	ctx := context.Background()

	for _, broken := range []string{
		`{"themes": {"kage": {"radius": 8}, "yomi": {"layout": "shrine"},}}`,
		``,
		`[]`,
		`{"themes": {"kage": {"radius": 99}, "yomi": {"radius": 4}}}`,
		`{"themes": {"yomi": {"layout": "bento"}}}`,
	} {
		writeRawFile(t, env.uiFile, []byte(broken))

		_, err := env.svc.ApplyUI(ctx, "", theme.UIOverride{BorderWidth: intPtr(2)}, theme.UIReset{})
		if !errors.Is(err, theme.ErrInvalidUIStore) || !strings.Contains(err.Error(), "ui.json") {
			t.Errorf("ApplyUI over %q: err = %v, want ErrInvalidUIStore naming the file", broken, err)
		}
		if _, err := env.svc.ApplyUI(ctx, "", theme.UIOverride{}, theme.UIReset{Theme: true}); !errors.Is(err, theme.ErrInvalidUIStore) {
			t.Errorf("reset over %q: err = %v, want ErrInvalidUIStore", broken, err)
		}
		if got := readFileStr(t, env.uiFile); got != broken {
			t.Errorf("broken ui.json was rewritten: %q -> %q", broken, got)
		}
		// The theme still loads and applies, with its own look.
		resolved, err := env.svc.Load("kage")
		if err != nil || resolved.UI.Radius != 14 {
			t.Errorf("Load(kage) over %q = (%+v, %v), want the theme's own radius", broken, resolved.UI, err)
		}
		st, err := env.svc.UIStatus("")
		if err != nil || !strings.Contains(st.FileError, "ui.json") || st.Values != st.Defaults {
			t.Errorf("UIStatus over %q = (%+v, %v), want the defaults and the file's error", broken, st, err)
		}
	}
}

// A hand edit is read on the next status: kaikid keeps no copy of the file.
func TestUIStatusReadsHandEditsAndListsCursors(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)

	writeRawFile(t, env.uiFile, []byte(`{"themes": {"kage": {"radius": 3, "cursor": "HandMade"}}}`))
	st, err := env.svc.UIStatus("")
	if err != nil {
		t.Fatalf("UIStatus: %v", err)
	}
	want := theme.UISettings{Radius: 3, BorderWidth: 1, GlowIntensity: 0.16, Layout: "glass", Cursor: "HandMade", CursorSize: 24, Launcher: theme.LauncherRofi}
	if st.Values != want || st.FileError != "" || st.File != env.uiFile {
		t.Errorf("status = %+v, want values %+v from %s", st, want, env.uiFile)
	}
	// Installed cursor themes only (Papirus-Dark has no cursors/), plus the
	// one in use, so the hub can show it selected.
	if !slices.Equal(st.Cursors, []string{"Bibata-Modern-Classic", "HandMade", "UserCursor"}) {
		t.Errorf("cursors = %v", st.Cursors)
	}
	if !slices.Equal(st.Layouts, []string{"glass", "ledger", "shrine"}) {
		t.Errorf("layouts = %v", st.Layouts)
	}
	if st.Limits.Radius != (theme.UIRange{Min: 0, Max: 48}) || st.Limits.BorderWidth != (theme.UIRange{Min: 0, Max: 8}) ||
		st.Limits.GlowIntensity != (theme.UIRange{Min: 0, Max: 1}) || st.Limits.CursorSize != (theme.UIRange{Min: 16, Max: 128}) {
		t.Errorf("limits = %+v", st.Limits)
	}

	yomi, err := env.svc.UIStatus("yomi")
	if err != nil || yomi.ThemeID != "yomi" || len(yomi.Overridden) != 0 {
		t.Errorf("UIStatus(yomi) = (%+v, %v)", yomi, err)
	}
}

// A deleted theme leaves no entry behind, and takes no cursor another theme's
// entry still names.
func TestThemeDeleteDropsItsUIEntry(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	ctx := context.Background()

	themes := filepath.Join(env.cfgDir, "kaiki", "themes")
	if err := os.MkdirAll(themes, 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(themes, "custom.json"), `{"label":"Custom","colors":{"bg0":"#111114","accent1":"#dcdcde"}}`)
	for _, id := range []string{"custom", "yomi"} {
		if _, err := env.svc.ApplyUI(ctx, id, theme.UIOverride{Radius: intPtr(5)}, theme.UIReset{}); err != nil {
			t.Fatalf("ApplyUI %s: %v", id, err)
		}
	}
	// A cursor theme that came with custom's bundle, and that yomi now uses.
	home := filepath.Dir(env.cfgDir)
	ownedCursor := filepath.Join(home, ".local", "share", "icons", "OwnedCursor", "cursors")
	manifests := filepath.Join(home, ".local", "share", "kaiki", "manifests")
	for _, dir := range []string{ownedCursor, manifests} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	writeJSONFile(t, filepath.Join(manifests, "custom.json"), `{"theme_id":"custom","cursors":["OwnedCursor"]}`)
	if _, err := env.svc.ApplyUI(ctx, "yomi", theme.UIOverride{Cursor: "OwnedCursor"}, theme.UIReset{}); err != nil {
		t.Fatalf("ApplyUI yomi cursor: %v", err)
	}

	if _, err := env.svc.Delete("custom", theme.DeleteOptions{NoBackup: true}); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if raw := readFileStr(t, env.uiFile); strings.Contains(raw, "custom") || !strings.Contains(raw, `"yomi"`) {
		t.Errorf("ui.json after deleting custom:\n%s", raw)
	}
	if !pathExistsForTest(ownedCursor) {
		t.Errorf("deleting custom removed the cursor theme yomi's entry selects")
	}
}

// An export carries the look in effect, like the fonts; an import brings the
// bundle's own look, so an entry left under the same id goes.
func TestThemeExportBakesUIOverrideAndImportDropsStaleEntry(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	ctx := context.Background()

	if _, err := env.svc.ApplyUI(ctx, "", theme.UIOverride{Radius: intPtr(8), Cursor: "UserCursor"}, theme.UIReset{}); err != nil {
		t.Fatalf("ApplyUI: %v", err)
	}
	arc := filepath.Join(t.TempDir(), "kage.tar.gz")
	if _, err := env.svc.Export(ctx, "kage", arc, theme.ExportOptions{}); err != nil {
		t.Fatalf("Export: %v", err)
	}
	if got := readTarEntryText(t, arc, "theme.json"); !strings.Contains(got, `"radius": 8`) || !strings.Contains(got, `"cursor": "UserCursor"`) {
		t.Errorf("exported theme.json lacks the look in effect:\n%s", got)
	}

	if _, err := env.svc.Import(ctx, arc, theme.ImportOptions{AsID: "kage-copy"}); err != nil {
		t.Fatalf("Import: %v", err)
	}
	if _, err := env.svc.ApplyUI(ctx, "kage-copy", theme.UIOverride{Radius: intPtr(20)}, theme.UIReset{}); err != nil {
		t.Fatalf("ApplyUI kage-copy: %v", err)
	}
	if _, err := env.svc.Import(ctx, arc, theme.ImportOptions{AsID: "kage-copy", Force: true}); err != nil {
		t.Fatalf("Import --force: %v", err)
	}
	st, err := env.svc.UIStatus("kage-copy")
	if err != nil || st.Values.Radius != 8 || len(st.Overridden) != 0 {
		t.Errorf("after re-import = (%+v, %v), want the bundle's radius 8 and no override", st, err)
	}
	if raw := readFileStr(t, env.uiFile); strings.Contains(raw, "kage-copy") || !strings.Contains(raw, `"kage"`) {
		t.Errorf("ui.json after re-import:\n%s", raw)
	}
}

// The status says where each value comes from, in the words of
// `kaiki config explain`: the theme until the user overrides the field.
func TestUIStatusNamesTheSourceOfEveryField(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)

	st, err := env.svc.UIStatus("")
	if err != nil {
		t.Fatalf("UIStatus: %v", err)
	}
	fromKage := origin.Source{Layer: origin.Theme, Theme: "kage"}
	want := origin.Sources{
		"radius": fromKage, "border_width": fromKage, "glow_intensity": fromKage, "layout": fromKage,
		"cursor": fromKage, "cursor_size": fromKage, "launcher": {Layer: origin.Default},
	}
	if !reflect.DeepEqual(st.Sources, want) {
		t.Errorf("sources = %+v, want %+v", st.Sources, want)
	}

	st, err = env.svc.ApplyUI(context.Background(), "", theme.UIOverride{Radius: intPtr(8), Cursor: "UserCursor"}, theme.UIReset{})
	if err != nil {
		t.Fatalf("ApplyUI: %v", err)
	}
	mine := origin.Source{Layer: origin.UserTheme, Theme: "kage", File: env.uiFile}
	if st.Sources["radius"] != mine || st.Sources["cursor"] != mine || st.Sources["layout"] != fromKage {
		t.Errorf("sources after the override = %+v", st.Sources)
	}

	// A theme file that names a cursor is its source.
	userTheme := filepath.Join(env.cfgDir, "kaiki", "themes", "mine.json")
	if err := os.MkdirAll(filepath.Dir(userTheme), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(userTheme, []byte(`{"extends":"kage","cursor":"UserCursor","cursor_size":32}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err = env.svc.UIStatus("mine")
	if err != nil {
		t.Fatalf("UIStatus mine: %v", err)
	}
	fromMine := origin.Source{Layer: origin.Theme, Theme: "mine", File: userTheme}
	if st.Sources["cursor"] != fromMine || st.Sources["cursor_size"] != fromMine || st.Sources["radius"] != fromKage {
		t.Errorf("sources of a theme with its own cursor = %+v", st.Sources)
	}
}

// What `kaiki config files` asks: a ui.json with a value out of range is broken.
func TestCheckUIStore(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	if err := env.svc.CheckUIStore(); err != nil {
		t.Errorf("no file: %v", err)
	}
	if err := os.WriteFile(env.uiFile, []byte(`{"themes":{"kage":{"radius":99}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.CheckUIStore(); !errors.Is(err, theme.ErrInvalidUIStore) || !strings.Contains(err.Error(), "radius 99") {
		t.Errorf("radius 99: %v", err)
	}
}

// Two programs write ui.json: kaikid for the hub, and `kaiki theme ui` or a
// theme delete when they run on their own. Each reads, changes and writes the
// whole file, so without one lock the slower writer drops the other's entry.
func TestConcurrentUIWritersKeepEachOthersEntries(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	const writers = 8
	themesDir := filepath.Join(env.cfgDir, "kaiki", "themes")
	if err := os.MkdirAll(themesDir, 0o750); err != nil {
		t.Fatal(err)
	}
	ids := make([]string, writers)
	for i := range ids {
		ids[i] = "mine" + strconv.Itoa(i)
		if err := os.WriteFile(filepath.Join(themesDir, ids[i]+".json"), []byte(`{"extends":"kage"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	errs := make(chan error, writers)
	for _, id := range ids {
		go func() {
			_, err := env.svc.ApplyUI(context.Background(), id, theme.UIOverride{Radius: intPtr(3)}, theme.UIReset{})
			errs <- err
		}()
	}
	for range ids {
		if err := <-errs; err != nil {
			t.Fatalf("ApplyUI: %v", err)
		}
	}
	for _, id := range ids {
		if st, err := env.svc.UIStatus(id); err != nil || !slices.Equal(st.Overridden, []string{"radius"}) {
			t.Errorf("%s: overridden = %v (%v), want its radius kept", id, st.Overridden, err)
		}
	}
}
