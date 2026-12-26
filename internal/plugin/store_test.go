package plugin_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newStore(t *testing.T, manifests map[string]string) (plugin.Store, string) {
	t.Helper()
	kaiki := filepath.Join(t.TempDir(), "kaiki")
	for name, body := range manifests {
		writeFile(t, filepath.Join(kaiki, "plugins", name, "plugin.json"), body)
	}
	return plugin.NewStore(kaiki), kaiki
}

func TestListReportsEveryFolderWithItsState(t *testing.T) {
	t.Parallel()
	store, kaiki := newStore(t, map[string]string{
		"jp-ocr": ocrManifest,
		"broken": `{"api": 1}`,
		"newer":  `{"api": 7, "name": "n"}`,
		"off":    `{"api": 1, "name": "Off"}`,
	})
	writeFile(t, filepath.Join(kaiki, "plugins.json"), `{"disabled": ["off", "gone"]}`)
	writeFile(t, filepath.Join(kaiki, "plugins", "README.md"), "not a plugin")
	writeFile(t, filepath.Join(kaiki, "plugins", "Bad_Name", "plugin.json"), ocrManifest)
	if err := os.Mkdir(filepath.Join(kaiki, "plugins", "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(kaiki, "plugins", "jp-ocr"), filepath.Join(kaiki, "plugins", "linked")); err != nil {
		t.Fatal(err)
	}

	list, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	got := map[string]plugin.Plugin{}
	var order []string
	for _, p := range list {
		got[p.Name] = p
		order = append(order, p.Name)
	}
	if strings.Join(order, ",") != "Bad_Name,broken,empty,jp-ocr,linked,newer,off" {
		t.Fatalf("names = %v", order)
	}
	ocr := got["jp-ocr"]
	if ocr.State != "enabled" || ocr.Title != "Japanese OCR" || len(ocr.Bar) != 1 || ocr.Error != "" ||
		ocr.Dir != filepath.Join(kaiki, "plugins", "jp-ocr") || ocr.Manifest != filepath.Join(ocr.Dir, "plugin.json") {
		t.Errorf("jp-ocr = %+v", ocr)
	}
	if p := got["off"]; p.State != "disabled" || p.Title != "Off" {
		t.Errorf("off = %+v", p)
	}
	for name, want := range map[string]string{
		"broken":   `"name" is required`,
		"newer":    "needs api 7",
		"empty":    "no plugin.json",
		"linked":   "symlink",
		"Bad_Name": "lowercase",
	} {
		if p := got[name]; p.State != "invalid" || !strings.Contains(p.Error, want) || len(p.Bar) != 0 {
			t.Errorf("%s = %+v, want invalid mentioning %q", name, p, want)
		}
	}
}

func TestListWithoutAPluginsFolderIsEmpty(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, nil)
	if list, err := store.List(); err != nil || len(list) != 0 {
		t.Errorf("List = (%v, %v)", list, err)
	}
}

// A manifest that is a symlink, or too large to be one, is never read.
func TestListRefusesLinkedAndOversizedManifests(t *testing.T) {
	t.Parallel()
	store, kaiki := newStore(t, map[string]string{"big": `{"api": 1, "name": "` + strings.Repeat("a", 70_000) + `"}`})
	outside := filepath.Join(t.TempDir(), "plugin.json")
	writeFile(t, outside, ocrManifest)
	if err := os.MkdirAll(filepath.Join(kaiki, "plugins", "link"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(kaiki, "plugins", "link", "plugin.json")); err != nil {
		t.Fatal(err)
	}
	list, err := store.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("List = (%+v, %v)", list, err)
	}
	for _, p := range list {
		if p.State != "invalid" || len(p.Bar) != 0 {
			t.Errorf("%s = %+v, want invalid", p.Name, p)
		}
	}
}

func TestSetEnabledKeepsTheDisabledSet(t *testing.T) {
	t.Parallel()
	store, kaiki := newStore(t, map[string]string{"jp-ocr": ocrManifest, "broken": `{`})
	settings := filepath.Join(kaiki, "plugins.json")

	for _, name := range []string{"jp-ocr", "broken", "jp-ocr"} {
		if err := store.SetEnabled(name, false); err != nil {
			t.Fatalf("disable %s: %v", name, err)
		}
	}
	var file struct {
		Disabled []string `json:"disabled"`
	}
	raw, _ := os.ReadFile(settings) //nolint:gosec // test-owned temp path
	if err := json.Unmarshal(raw, &file); err != nil || strings.Join(file.Disabled, ",") != "broken,jp-ocr" {
		t.Fatalf("plugins.json = %s (%v)", raw, err)
	}
	if err := store.SetEnabled("jp-ocr", true); err != nil {
		t.Fatal(err)
	}
	list, _ := store.List()
	if list[1].Name != "jp-ocr" || list[1].State != "enabled" {
		t.Errorf("after enable: %+v", list[1])
	}

	for _, name := range []string{"missing", "../jp-ocr", ""} {
		if err := store.SetEnabled(name, false); !errors.Is(err, plugin.ErrNotFound) {
			t.Errorf("disable %q = %v, want ErrNotFound", name, err)
		}
	}
}

// A plugins.json with a typo is reported and left alone, not replaced by an
// empty set that would switch every disabled plugin back on.
func TestBrokenSettingsFileIsNeverOverwritten(t *testing.T) {
	t.Parallel()
	store, kaiki := newStore(t, map[string]string{"jp-ocr": ocrManifest})
	settings := filepath.Join(kaiki, "plugins.json")
	writeFile(t, settings, `{"disabled": ["jp-ocr"`)

	if _, err := store.List(); err == nil {
		t.Error("List read a broken plugins.json")
	}
	if err := store.SetEnabled("jp-ocr", true); err == nil {
		t.Error("SetEnabled overwrote a broken plugins.json")
	}
	if _, err := command(store, "jp-ocr", "ocr"); err == nil {
		t.Error("Command ran with a broken plugins.json")
	}
	if _, err := store.SyncBar(); err == nil {
		t.Error("SyncBar wrote with a broken plugins.json")
	}
	if raw, _ := os.ReadFile(settings); string(raw) != `{"disabled": ["jp-ocr"` { //nolint:gosec // test-owned temp path
		t.Errorf("plugins.json changed: %s", raw)
	}
}

func TestCommandReturnsOnlyWhatAnEnabledValidPluginDeclares(t *testing.T) {
	t.Parallel()
	store, _ := newStore(t, map[string]string{
		"jp-ocr": ocrManifest,
		"off":    ocrManifest,
		"broken": `{"api": 1, "name": "n", "bar": [{"id": "ocr", "icon": "x", "run": ["sh", "a\nb"]}]}`,
	})
	if err := store.SetEnabled("off", false); err != nil {
		t.Fatal(err)
	}
	argv, err := command(store, "jp-ocr", "ocr")
	if err != nil || strings.Join(argv, "|") != "kaiki-ocr|--region" {
		t.Fatalf("Command = (%q, %v)", argv, err)
	}
	for _, tc := range []struct {
		name, id string
		want     error
	}{
		{"jp-ocr", "other", plugin.ErrNotFound},
		{"missing", "ocr", plugin.ErrNotFound},
		{"../jp-ocr", "ocr", plugin.ErrNotFound},
		{"jp-ocr/../jp-ocr", "ocr", plugin.ErrNotFound},
		{"off", "ocr", plugin.ErrDisabled},
		{"broken", "ocr", plugin.ErrInvalid},
	} {
		if argv, err := command(store, tc.name, tc.id); !errors.Is(err, tc.want) || argv != nil {
			t.Errorf("Command(%q, %q) = (%q, %v), want %v", tc.name, tc.id, argv, err, tc.want)
		}
	}
}

const emptyBar = `// Auto-generated by kaiki from the plugins in ~/.config/kaiki/plugins. Do not edit:
// it is rewritten when a plugin is installed, removed, enabled or disabled.
{
  "group/kaiki-plugins": {
    "orientation": "inherit",
    "modules": []
  }
}
`

func TestSyncBarWritesOneModulePerEnabledButton(t *testing.T) {
	t.Parallel()
	store, kaiki := newStore(t, map[string]string{
		"jp-ocr": ocrManifest,
		"a":      `{"api": 1, "name": "A", "bar": [{"id": "x", "icon": "X", "run": ["x"]}, {"id": "y", "icon": "\"\\", "tooltip": "100% \"y\"", "run": ["y"]}]}`,
		"off":    ocrManifest,
		"broken": `{"api": 1}`,
	})
	if err := store.SetEnabled("off", false); err != nil {
		t.Fatal(err)
	}
	barFile := filepath.Join(kaiki, "generated", "waybar-plugins.jsonc")

	changed, err := store.SyncBar()
	if err != nil || !changed {
		t.Fatalf("SyncBar = (%v, %v)", changed, err)
	}
	want := `// Auto-generated by kaiki from the plugins in ~/.config/kaiki/plugins. Do not edit:
// it is rewritten when a plugin is installed, removed, enabled or disabled.
{
  "group/kaiki-plugins": {
    "orientation": "inherit",
    "modules": [
      "custom/a_x",
      "custom/a_y",
      "custom/jp-ocr_ocr"
    ]
  },
  "custom/a_x": {
    "format": "X",
    "tooltip-format": "A",
    "on-click": "kaiki plugin run a x"
  },
  "custom/a_y": {
    "format": "\"\\",
    "tooltip-format": "100% \"y\"",
    "on-click": "kaiki plugin run a y"
  },
  "custom/jp-ocr_ocr": {
    "format": "󰊄",
    "tooltip-format": "OCR a region",
    "on-click": "kaiki plugin run jp-ocr ocr"
  }
}
`
	got, _ := os.ReadFile(barFile) //nolint:gosec // test-owned temp path
	if string(got) != want {
		t.Errorf("bar file:\n%s\nwant:\n%s", got, want)
	}
	if changed, err := store.SyncBar(); err != nil || changed {
		t.Errorf("second SyncBar = (%v, %v), want unchanged", changed, err)
	}

	for _, name := range []string{"a", "jp-ocr"} {
		if err := store.SetEnabled(name, false); err != nil {
			t.Fatal(err)
		}
	}
	if changed, err := store.SyncBar(); err != nil || !changed {
		t.Fatalf("SyncBar after disable = (%v, %v)", changed, err)
	}
	if got, _ := os.ReadFile(barFile); string(got) != emptyBar { //nolint:gosec // test-owned temp path
		t.Errorf("bar file with everything off:\n%s", got)
	}
}

// A button without a tooltip shows the plugin's name, which may hold what
// Waybar reads in "tooltip-format": braces are its format fields and the
// rest is Pango markup. Unescaped, "R&D {tools}" would cost the button its
// label, because Waybar drops the whole format on an error.
func TestSyncBarEscapesThePluginNameUsedAsATooltip(t *testing.T) {
	t.Parallel()
	store, kaiki := newStore(t, map[string]string{
		"rd": `{"api": 1, "name": "R&D {tools} <b>", "bar": [{"id": "x", "icon": "X", "run": ["x"]}]}`,
	})
	if _, err := store.SyncBar(); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(kaiki, "generated", "waybar-plugins.jsonc")) //nolint:gosec // test-owned temp path
	if want := `"tooltip-format": "R&amp;D {{tools}} &lt;b&gt;"`; !strings.Contains(string(got), want) {
		t.Errorf("bar file:\n%s\nwant a line with %s", got, want)
	}
}

// plugins.json is read strictly: a file that is valid JSON but not the
// object KaikiDE writes (a typo in the key, null) must not read as "nothing
// is disabled".
func TestSettingsFileThatIsNotTheDisabledSetIsRefused(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`null`, `[]`, `{"disable": ["jp-ocr"]}`, `{"disabled": ["jp-ocr"]} {}`, `{"disabled": "jp-ocr"}`, ``} {
		store, kaiki := newStore(t, map[string]string{"jp-ocr": ocrManifest})
		writeFile(t, filepath.Join(kaiki, "plugins.json"), body)
		if _, err := command(store, "jp-ocr", "ocr"); err == nil {
			t.Errorf("plugins.json %q: a command ran", body)
		}
	}
	for _, body := range []string{`{}`, `{"disabled": []}`, `{"disabled": null}`, "{\"disabled\": [\"other\"]}\n"} {
		store, kaiki := newStore(t, map[string]string{"jp-ocr": ocrManifest})
		writeFile(t, filepath.Join(kaiki, "plugins.json"), body)
		if _, err := command(store, "jp-ocr", "ocr"); err != nil {
			t.Errorf("plugins.json %q: %v", body, err)
		}
	}
}

// The file must exist even with no plugins, so Waybar's include finds it.
func TestSyncBarWithoutPluginsWritesAnEmptyGroup(t *testing.T) {
	t.Parallel()
	store, kaiki := newStore(t, nil)
	if changed, err := store.SyncBar(); err != nil || !changed {
		t.Fatalf("SyncBar = (%v, %v)", changed, err)
	}
	if got, _ := os.ReadFile(filepath.Join(kaiki, "generated", "waybar-plugins.jsonc")); string(got) != emptyBar { //nolint:gosec // test-owned temp path
		t.Errorf("bar file:\n%s", got)
	}
}

func TestBarIncluded(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	with := filepath.Join(dir, "with.jsonc")
	without := filepath.Join(dir, "without.jsonc")
	half := filepath.Join(dir, "half.jsonc")
	writeFile(t, with, `{"include": ["~/.config/kaiki/generated/waybar-plugins.jsonc"], "modules-right": ["group/kaiki-plugins"]}`)
	writeFile(t, without, `{"modules-right": ["clock"]}`)
	writeFile(t, half, `{"include": ["~/.config/kaiki/generated/waybar-plugins.jsonc"]}`)
	for path, want := range map[string]plugin.BarStatus{
		with:                           plugin.BarReady,
		without:                        plugin.BarNotIncluded,
		half:                           plugin.BarNotIncluded,
		filepath.Join(dir, "no.jsonc"): plugin.BarNoConfig,
	} {
		if got := plugin.BarIncluded(path); got != want {
			t.Errorf("BarIncluded(%s) = %v, want %v", filepath.Base(path), got, want)
		}
	}
}

func command(s plugin.Store, name, id string) ([]string, error) {
	_, b, err := s.Cell(name, id)
	return b.Run, err
}

// A live cell reaches the bar as two names, like a click; what it shows comes
// through kaiki.
func TestRenderBarOfALiveCell(t *testing.T) {
	t.Parallel()
	out := string(plugin.RenderBar([]plugin.Plugin{{
		Name: "ocr", Title: "OCR", State: plugin.StateEnabled,
		Bar: []plugin.Button{{ID: "last", Icon: "x", Stream: []string{"kaiki-ocr", "$(reboot)"}}},
	}}))
	for _, want := range []string{`"exec": "kaiki plugin stream ocr last"`, `"return-type": "json"`, `"format": "{}"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in\n%s", want, out)
		}
	}
	if strings.Contains(out, "on-click") || strings.Contains(out, "reboot") {
		t.Errorf("the cell has no click and its program is named:\n%s", out)
	}
}
