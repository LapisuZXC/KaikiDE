package deploy_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

const ocrPlugin = `{"api": 1, "name": "Japanese OCR", "description": "Screen OCR to clipboard",
 "bar": [{"id": "ocr", "icon": "J", "tooltip": "OCR a region", "run": ["kaiki-ocr", "--region"]},
         {"id": "full", "icon": "F", "run": ["sh", "-c", "grim - | tesseract - -"]}]}`

// The plan of a pack with a plugin names every command a button would run,
// and writes nothing; the apply installs the manifest and the bar file, and
// rollback takes both back.
func TestPackPluginPlanApplyRollback(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	pack := v2Pack(t, "kaiki-jp", map[string]string{"plugins/jp-ocr/plugin.json": ocrPlugin})
	dst := filepath.Join(cfg, "kaiki", "plugins", "jp-ocr", "plugin.json")
	barFile := filepath.Join(cfg, "kaiki", "generated", "waybar-plugins.jsonc")

	plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if len(plan.Plugins) != 1 {
		t.Fatalf("plan plugins = %+v", plan.Plugins)
	}
	p := plan.Plugins[0]
	if p.Name != "jp-ocr" || p.Title != "Japanese OCR" || p.Description != "Screen OCR to clipboard" || p.Replaces || p.Disabled || len(p.Bar) != 2 {
		t.Fatalf("plan plugin = %+v", p)
	}
	if strings.Join(p.Bar[0].Run, "|") != "kaiki-ocr|--region" || strings.Join(p.Bar[1].Run, "|") != "sh|-c|grim - | tesseract - -" {
		t.Errorf("plan commands = %+v", p.Bar)
	}
	if !strings.Contains(strings.Join(plan.Modules, ","), "plugins") {
		t.Errorf("plan modules = %v", plan.Modules)
	}
	var planned []string
	for _, a := range plan.Actions {
		planned = append(planned, a.Name+" "+a.Status+" "+a.Path)
	}
	if strings.Join(planned, "\n") != "plugin dry-run "+dst+"\nplugin-bar dry-run "+barFile {
		t.Errorf("plan actions = %v", planned)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki"))

	rep := applyPack(t, svc, deploy.PackOptions{Path: pack})
	if got := readStr(t, dst); got != ocrPlugin {
		t.Errorf("installed manifest = %q", got)
	}
	bar := readStr(t, barFile)
	for _, want := range []string{`"custom/jp-ocr_ocr"`, `"on-click": "kaiki plugin run jp-ocr ocr"`, `"on-click": "kaiki plugin run jp-ocr full"`} {
		if !strings.Contains(bar, want) {
			t.Errorf("bar file lacks %s:\n%s", want, bar)
		}
	}
	if strings.Contains(bar, "tesseract") || strings.Contains(bar, "kaiki-ocr") {
		t.Errorf("a plugin command reached the bar file:\n%s", bar)
	}
	if info, err := os.Stat(dst); err != nil || info.Mode().Perm() != 0o644 {
		t.Errorf("manifest mode = %v (%v), want 0644", info.Mode(), err)
	}
	if rep.SnapshotID == "" || len(rep.Plugins) != 1 {
		t.Errorf("report = %+v", rep)
	}

	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "plugins"))
	assertMissing(t, barFile)
}

// A second apply says it replaces the plugin, and a plugin the user switched
// off stays off: the pack never writes plugins.json.
func TestPackPluginReapplyKeepsTheUsersSwitch(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	pack := v2Pack(t, "kaiki-jp", map[string]string{"plugins/jp-ocr/plugin.json": ocrPlugin})
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	barFile := filepath.Join(cfg, "kaiki", "generated", "waybar-plugins.jsonc")
	before := readStr(t, barFile)
	settings := filepath.Join(cfg, "kaiki", "plugins.json")
	mustWriteFile(t, settings, `{"disabled": ["jp-ocr"]}`)

	plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if len(plan.Plugins) != 1 || !plan.Plugins[0].Replaces || !plan.Plugins[0].Disabled {
		t.Fatalf("plan = %+v", plan.Plugins)
	}
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	if got := readStr(t, settings); got != `{"disabled": ["jp-ocr"]}` {
		t.Errorf("plugins.json = %q", got)
	}
	if bar := readStr(t, barFile); strings.Contains(bar, "jp-ocr") {
		t.Errorf("a disabled plugin got a button:\n%s", bar)
	}

	// Rollback puts the bar file back as it was before this apply and then
	// brings it in line with the switch, which the snapshot does not cover.
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if bar := readStr(t, barFile); strings.Contains(bar, "jp-ocr") || bar == before {
		t.Errorf("bar file after rollback shows a disabled plugin:\n%s", bar)
	}
	if got := readStr(t, filepath.Join(cfg, "kaiki", "plugins", "jp-ocr", "plugin.json")); got != ocrPlugin {
		t.Errorf("rollback of the second apply removed the first: %q", got)
	}
}

func TestPackPluginRefusals(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"invalid manifest":   {map[string]string{"plugins/a/plugin.json": `{"api": 1}`}, `plugins/a: "name" is required`},
		"newer api":          {map[string]string{"plugins/a/plugin.json": `{"api": 3, "name": "n"}`}, "plugins/a: needs api 3"},
		"hub tab":            {map[string]string{"plugins/a/plugin.json": `{"api": 1, "name": "n", "hub_tab": {"title": "T", "qml": "Tab.qml"}}`}, "hub_tab"},
		"shell in a name":    {map[string]string{"plugins/a/plugin.json": `{"api": 1, "name": "n", "bar": [{"id": "x;reboot", "icon": "x", "run": ["p"]}]}`}, "bar button id"},
		"escape sequence":    {map[string]string{"plugins/a/plugin.json": `{"api": 1, "name": "n", "bar": [{"id": "x", "icon": "x", "run": ["p", "\u001b[2K"]}]}`}, "run"},
		"panel api 1":        {map[string]string{"plugins/a/plugin.json": `{"api": 1, "name": "n", "panel": {"file": "Panel.qml"}}`, "plugins/a/Panel.qml": "Item {}"}, "needs api 2"},
		"panel missing":      {map[string]string{"plugins/a/plugin.json": `{"api": 2, "name": "n", "panel": {"file": "Panel.qml"}}`}, "has no Panel.qml"},
		"panel elsewhere":    {map[string]string{"plugins/a/plugin.json": `{"api": 2, "name": "n", "panel": {"file": "../b/Panel.qml"}}`}, "panel file"},
		"panel too wide":     {map[string]string{"plugins/a/plugin.json": `{"api": 2, "name": "n", "panel": {"file": "Panel.qml", "width": 9000}}`, "plugins/a/Panel.qml": "Item {}"}, "panel size"},
		"script by a panel":  {map[string]string{"plugins/a/plugin.json": `{"api": 2, "name": "n", "panel": {"file": "Panel.qml"}}`, "plugins/a/Panel.qml": "Item {}", "plugins/a/run.sh": "x"}, "only the regular .qml"},
		"panel too large":    {map[string]string{"plugins/a/plugin.json": `{"api": 2, "name": "n", "panel": {"file": "Panel.qml"}}`, "plugins/a/Panel.qml": strings.Repeat(" ", 300_000)}, "larger than"},
		"no manifest":        {map[string]string{"plugins/a/README.md": "x"}, "plugins/a"},
		"qml beside it":      {map[string]string{"plugins/a/plugin.json": ocrPlugin, "plugins/a/Tab.qml": "Item {}"}, "only plugin.json"},
		"script beside it":   {map[string]string{"plugins/a/plugin.json": ocrPlugin, "plugins/a/run.sh": "#!/bin/sh"}, "only plugin.json"},
		"dotfile beside it":  {map[string]string{"plugins/a/plugin.json": ocrPlugin, "plugins/a/.hidden": "x"}, "only plugin.json"},
		"nested folder":      {map[string]string{"plugins/a/plugin.json": ocrPlugin, "plugins/a/bin/tool": "x"}, "only plugin.json"},
		"bad folder name":    {map[string]string{"plugins/Bad_Name/plugin.json": ocrPlugin}, "Bad_Name"},
		"dotted folder name": {map[string]string{"plugins/a.b/plugin.json": ocrPlugin}, "a.b"},
		"loose file":         {map[string]string{"plugins/plugin.json": ocrPlugin}, "one real folder per plugin"},
		"oversized manifest": {map[string]string{"plugins/a/plugin.json": `{"api": 1, "name": "n", "description": "` + strings.Repeat(" ", 70_000) + `"}`}, "larger"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			pack := v2Pack(t, "p", tc.files)
			for _, dry := range []bool{true, false} {
				_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, DryRun: dry})
				if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("dry=%v: err = %v, want ErrInvalidPack mentioning %q", dry, err, tc.want)
				}
			}
			assertMissing(t, filepath.Join(cfg, "kaiki"))
		})
	}
}

// A plugin folder or manifest that is a symlink is refused wherever it
// points: inside the pack it could alias a file checked under another name.
func TestPackPluginRefusesSymlinks(t *testing.T) {
	t.Parallel()
	outside := filepath.Join(t.TempDir(), "elsewhere")
	mustWriteFile(t, filepath.Join(outside, "plugin.json"), ocrPlugin)
	link := func(target, rel string) func(t *testing.T, pack string) {
		return func(t *testing.T, pack string) {
			t.Helper()
			path := filepath.Join(pack, filepath.FromSlash(rel))
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, setup := range map[string]func(t *testing.T, pack string){
		"plugins dir":      link(outside, "plugins"),
		"plugin folder":    link(outside, "plugins/a"),
		"manifest":         link(filepath.Join(outside, "plugin.json"), "plugins/a/plugin.json"),
		"manifest in pack": link("../b/plugin.json", "plugins/a/plugin.json"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			pack := v2Pack(t, "p", map[string]string{"plugins-src/b/plugin.json": ocrPlugin})
			if name == "manifest in pack" {
				mustWriteFile(t, filepath.Join(pack, "plugins", "b", "plugin.json"), ocrPlugin)
			}
			setup(t, pack)
			if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack}); !errors.Is(err, deploy.ErrInvalidPack) {
				t.Errorf("err = %v, want ErrInvalidPack", err)
			}
			assertMissing(t, filepath.Join(cfg, "kaiki"))
		})
	}
}

// A pack does not write through a symlink the user put where a plugin goes.
func TestPackPluginNeverWritesThroughASymlink(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{"plugins", "plugins/jp-ocr", "plugins/jp-ocr/plugin.json"} {
		svc, cfg := packV2Home(t)
		elsewhere := t.TempDir()
		target := elsewhere
		if strings.HasSuffix(rel, ".json") {
			target = filepath.Join(elsewhere, "mine.json")
			mustWriteFile(t, target, "mine")
		}
		path := filepath.Join(cfg, "kaiki", filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
		pack := v2Pack(t, "p", map[string]string{"plugins/jp-ocr/plugin.json": ocrPlugin})
		if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack}); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Errorf("%s: err = %v, want a symlink refusal", rel, err)
		}
		entries, _ := os.ReadDir(elsewhere)
		if len(entries) > 1 || (len(entries) == 1 && readStr(t, filepath.Join(elsewhere, "mine.json")) != "mine") {
			t.Errorf("%s: the pack wrote through the symlink: %v", rel, entries)
		}
	}
}

// Only a version 2 pack carries plugins; an older one says what it left out.
func TestPackPluginNeedsVersion2(t *testing.T) {
	t.Parallel()
	for name, manifest := range map[string]string{"version 1": `{"version": 1, "name": "old"}`, "no manifest": ""} {
		svc, cfg := packV2Home(t)
		pack := filepath.Join(t.TempDir(), "old")
		mustWriteFile(t, filepath.Join(pack, "plugins", "jp-ocr", "plugin.json"), ocrPlugin)
		mustWriteFile(t, filepath.Join(pack, "wm", "anim.json"), "{}\n")
		if manifest != "" {
			mustWriteFile(t, filepath.Join(pack, "pack.json"), manifest)
		}
		rep := applyPack(t, svc, deploy.PackOptions{Path: pack})
		if len(rep.Plugins) != 0 || !strings.Contains(strings.Join(rep.Notes, "\n"), `plugins/ is not applied: only a pack with "version": 2`) {
			t.Errorf("%s: report = %+v", name, rep)
		}
		assertMissing(t, filepath.Join(cfg, "kaiki", "plugins"))
		if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack, Modules: []string{"plugins"}}); err != nil {
			t.Errorf("%s: --only=plugins: %v", name, err)
		}
		assertMissing(t, filepath.Join(cfg, "kaiki", "plugins"))
	}
}

func TestPackPluginModuleSwitches(t *testing.T) {
	t.Parallel()
	files := map[string]string{"plugins/jp-ocr/plugin.json": ocrPlugin, "wm/anim.json": "{}\n"}

	svc, cfg := packV2Home(t)
	rep := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", files), Modules: []string{"plugins"}})
	if len(rep.Plugins) != 1 {
		t.Errorf("--only=plugins: %+v", rep)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "anim.json"))

	svc, cfg = packV2Home(t)
	rep = applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", files), Modules: []string{"wm"}})
	if len(rep.Plugins) != 0 {
		t.Errorf("--only=wm: %+v", rep.Plugins)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "plugins"))
	assertMissing(t, filepath.Join(cfg, "kaiki", "generated"))

	svc, cfg = packV2Home(t)
	off := v2Pack(t, "p", files)
	mustWriteFile(t, filepath.Join(off, "pack.json"), `{"version": 2, "name": "p", "modules": {"plugins": {"enabled": false}}}`)
	// An invalid plugin in a switched-off module is not read at all.
	mustWriteFile(t, filepath.Join(off, "plugins", "jp-ocr", "plugin.json"), `{`)
	rep = applyPack(t, svc, deploy.PackOptions{Path: off})
	if len(rep.Plugins) != 0 {
		t.Errorf("disabled module: %+v", rep.Plugins)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "plugins"))
}

// The buttons show only when the user's bar includes the generated file; the
// plan says so when it does not.
func TestPackPluginNotesABarThatWillNotShowIt(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	pack := v2Pack(t, "p", map[string]string{"plugins/jp-ocr/plugin.json": ocrPlugin})
	bar := filepath.Join(cfg, "waybar", "config.jsonc")

	if plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true}); len(plan.Notes) != 0 {
		t.Errorf("no bar config yet, notes = %v", plan.Notes)
	}
	mustWriteFile(t, bar, `{"modules-right": ["clock"]}`)
	plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if len(plan.Notes) != 1 || !strings.Contains(plan.Notes[0], bar) || !strings.Contains(plan.Notes[0], "waybar-plugins.jsonc") || !strings.Contains(plan.Notes[0], "group/kaiki-plugins") {
		t.Errorf("notes = %v", plan.Notes)
	}
	mustWriteFile(t, bar, `{"include": ["~/.config/kaiki/generated/waybar-plugins.jsonc"], "modules-right": ["group/kaiki-plugins"]}`)
	if plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true}); len(plan.Notes) != 0 {
		t.Errorf("bar includes it, notes = %v", plan.Notes)
	}
}

func TestListPacksShowsPlugins(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	mustWriteFile(t, filepath.Join(repo, "packs", "jp", "pack.json"), `{"version": 2, "name": "jp"}`)
	mustWriteFile(t, filepath.Join(repo, "packs", "jp", "plugins", "jp-ocr", "plugin.json"), ocrPlugin)
	mustWriteFile(t, filepath.Join(repo, "packs", "bad", "pack.json"), `{"version": 2, "name": "bad"}`)
	mustWriteFile(t, filepath.Join(repo, "packs", "bad", "plugins", "x", "plugin.json"), `{"api": 1}`)

	listing, err := deploy.ListPacks(repo)
	if err != nil || len(listing.Packs) != 2 {
		t.Fatalf("ListPacks = (%+v, %v)", listing, err)
	}
	bad, jp := listing.Packs[0], listing.Packs[1]
	if strings.Join(jp.Modules, ",") != "plugins" || strings.Join(jp.Plugins, ",") != "jp-ocr" || jp.Error != "" {
		t.Errorf("jp = %+v", jp)
	}
	if !strings.Contains(bad.Error, "plugins/x") || len(bad.Modules) != 0 {
		t.Errorf("bad = %+v", bad)
	}
}

// deploy apply leaves the bar file in place, empty, so the include in the
// starter Waybar config always finds it; rollback removes it again.
func TestDeployApplyWritesTheBarFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	barFile := filepath.Join(cfg, "kaiki", "generated", "waybar-plugins.jsonc")

	plan, err := svc.Apply(context.Background(), deploy.ApplyOptions{Profiles: []string{"base"}, DryRun: true, SkipSystemd: true})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range plan.Actions {
		found = found || (a.Name == "waybar-plugins" && a.Status == "dry-run" && a.Path == barFile)
	}
	if !found {
		t.Errorf("plan has no waybar-plugins action: %+v", plan.Actions)
	}
	assertMissing(t, barFile)

	if _, err := svc.Apply(context.Background(), deploy.ApplyOptions{Profiles: []string{"base"}, SkipSystemd: true}); err != nil {
		t.Fatal(err)
	}
	if bar := readStr(t, barFile); !strings.Contains(bar, `"modules": []`) {
		t.Errorf("bar file = %s", bar)
	}
	starter := readStr(t, filepath.Join(cfg, "waybar", "config.jsonc"))
	if !strings.Contains(starter, `"~/.config/kaiki/generated/waybar-plugins.jsonc"`) || !strings.Contains(starter, `"group/kaiki-plugins"`) {
		t.Errorf("the starter Waybar config does not show plugin buttons")
	}
	if _, err := svc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, barFile)
}

// A plugins.json with a typo must not fail the install of the desktop.
func TestDeployApplySurvivesABrokenPluginsFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "plugins.json"), `{"disabled": [`)
	rep, err := svc.Apply(context.Background(), deploy.ApplyOptions{Profiles: []string{"base"}, SkipSystemd: true})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	for _, a := range rep.Actions {
		if a.Name == "waybar-plugins" && (a.Status != "skipped" || !strings.Contains(a.Detail, "plugins.json")) {
			t.Errorf("waybar-plugins = %+v, want skipped naming plugins.json", a)
		}
	}
	if got := readStr(t, filepath.Join(cfg, "kaiki", "plugins.json")); got != `{"disabled": [` {
		t.Errorf("plugins.json = %q", got)
	}
}

// An export carries the installed plugins back, as a version 2 pack, and
// applies again; without plugins it stays version 1.
func TestExportPackCarriesPlugins(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "anim.json"), "{}\n")
	plain := filepath.Join(t.TempDir(), "plain")
	rep, err := svc.ExportPack(context.Background(), deploy.PackExportOptions{Output: plain})
	if err != nil || strings.Join(rep.Modules, ",") != "themes,wm,apps,packages" {
		t.Fatalf("export without plugins = (%+v, %v)", rep, err)
	}
	var manifest deploy.PackManifest
	if err := json.Unmarshal([]byte(readStr(t, filepath.Join(plain, "pack.json"))), &manifest); err != nil || manifest.Version != 1 {
		t.Errorf("manifest without plugins = (%+v, %v)", manifest, err)
	}

	mustWriteFile(t, filepath.Join(cfg, "kaiki", "plugins", "jp-ocr", "plugin.json"), ocrPlugin)
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "plugins", "broken", "plugin.json"), `{`)
	out := filepath.Join(t.TempDir(), "mine")
	rep, err = svc.ExportPack(context.Background(), deploy.PackExportOptions{Output: out})
	if err != nil || strings.Join(rep.Modules, ",") != "themes,wm,apps,packages,plugins" {
		t.Fatalf("export = (%+v, %v)", rep, err)
	}
	if got := readStr(t, filepath.Join(out, "plugins", "jp-ocr", "plugin.json")); got != ocrPlugin {
		t.Errorf("exported manifest = %q", got)
	}
	assertMissing(t, filepath.Join(out, "plugins", "broken"))
	if err := json.Unmarshal([]byte(readStr(t, filepath.Join(out, "pack.json"))), &manifest); err != nil || manifest.Version != 2 {
		t.Errorf("manifest with plugins = (%+v, %v)", manifest, err)
	}

	other, otherCfg := packV2Home(t)
	plan := applyPack(t, other, deploy.PackOptions{Path: out})
	if len(plan.Plugins) != 1 || readStr(t, filepath.Join(otherCfg, "kaiki", "plugins", "jp-ocr", "plugin.json")) != ocrPlugin {
		t.Errorf("the export did not apply: %+v", plan.Plugins)
	}
}

// The panel's code comes and goes with the plugin, is named in the plan, and
// counts as one plugin however many files it has.
func TestPackPluginWithAPanel(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	manifest := `{"api": 2, "name": "OCR", "panel": {"file": "Panel.qml", "width": 500}}`
	pack := v2Pack(t, "jp", map[string]string{
		"plugins/ocr/plugin.json": manifest, "plugins/ocr/Panel.qml": "Item {}", "plugins/ocr/Aside.qml": "Item { }",
	})
	dir := filepath.Join(cfg, "kaiki", "plugins", "ocr")
	plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if len(plan.Plugins) != 1 || !slices.Equal(plan.Plugins[0].PanelFiles, []string{"Panel.qml", "Aside.qml"}) {
		t.Fatalf("plan = %+v", plan.Plugins)
	}
	assertMissing(t, dir)
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	if got := readStr(t, filepath.Join(dir, "Aside.qml")); got != "Item { }" {
		t.Errorf("Aside.qml = %q", got)
	}
	packs, err := svc.InstalledPacks()
	if err != nil || len(packs) != 1 || !slices.Equal(packs[0].Plugins, []string{"ocr"}) {
		t.Errorf("installed = %+v, %v", packs, err)
	}

	out := filepath.Join(t.TempDir(), "mine")
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "anim.json"), "{}\n")
	if _, err := svc.ExportPack(context.Background(), deploy.PackExportOptions{Output: out}); err != nil {
		t.Fatal(err)
	}
	if got := readStr(t, filepath.Join(out, "plugins", "ocr", "Aside.qml")); got != "Item { }" {
		t.Errorf("exported Aside.qml = %q", got)
	}

	// The next version of the pack has one file less.
	next := v2Pack(t, "jp", map[string]string{"plugins/ocr/plugin.json": manifest, "plugins/ocr/Panel.qml": "Item {}"})
	applyPack(t, svc, deploy.PackOptions{Path: next})
	assertMissing(t, filepath.Join(dir, "Aside.qml"))
	if _, err := svc.RemovePack(context.Background(), deploy.RemoveOptions{Name: "jp"}); err != nil {
		t.Fatal(err)
	}
	assertMissing(t, dir)
}

const panelPlugin = `{"api": 2, "name": "OCR", "panel": {"file": "Panel.qml"}}`

func ocrState(t *testing.T, cfg string) string {
	t.Helper()
	p, err := plugin.NewStore(filepath.Join(cfg, "kaiki")).Find("ocr")
	if err != nil {
		t.Fatal(err)
	}
	return string(p.State) + p.Error
}

// The user's manifest stays, and with it the file it names.
func TestUpgradeKeepsThePanelOfAnEditedManifest(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	dir := filepath.Join(cfg, "kaiki", "plugins", "ocr")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "jp", map[string]string{"plugins/ocr/plugin.json": panelPlugin, "plugins/ocr/Panel.qml": "one"})})
	mustWriteFile(t, filepath.Join(dir, "plugin.json"), `{"api": 2, "name": "Mine", "panel": {"file": "Panel.qml", "width": 900}}`)
	next := v2Pack(t, "jp", map[string]string{"plugins/ocr/plugin.json": `{"api": 2, "name": "OCR", "panel": {"file": "Main.qml"}}`, "plugins/ocr/Main.qml": "two"})
	applyPack(t, svc, deploy.PackOptions{Path: next})
	if got := ocrState(t, cfg); got != "enabled" {
		t.Errorf("with the user's manifest: %s", got)
	}
	applyPack(t, svc, deploy.PackOptions{Path: next, ReplaceEdited: []string{deploy.ReplaceAllEdited}})
	if got := ocrState(t, cfg); got != "enabled" {
		t.Errorf("with the pack's manifest: %s", got)
	}
	assertMissing(t, filepath.Join(dir, "Panel.qml"))
}

// A pack that lost a plugin to another keeps the files only it had, and no say
// in whether the plugin is on.
func TestPackThatLostAPluginDoesNotSwitchIt(t *testing.T) {
	t.Parallel()
	first := map[string]string{"plugins/ocr/plugin.json": panelPlugin, "plugins/ocr/Panel.qml": "a", "plugins/ocr/Helper.qml": "a"}
	second := map[string]string{"plugins/ocr/plugin.json": panelPlugin, "plugins/ocr/Panel.qml": "b"}
	sw := func(t *testing.T, svc *deploy.Service, on bool) {
		t.Helper()
		if _, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "pa", On: on}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("disable", func(t *testing.T) {
		t.Parallel()
		svc, cfg := packV2Home(t)
		applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pa", first)})
		applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", second), TakeOver: true})
		sw(t, svc, false)
		if got := ocrState(t, cfg); got != "enabled" {
			t.Errorf("the other pack's plugin is %s", got)
		}
	})
	for _, how := range []string{"enable", "remove"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pa", first)})
			sw(t, svc, false)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", second), TakeOver: true})
			if err := plugin.NewStore(filepath.Join(cfg, "kaiki")).Switch(nil, []string{"ocr"}); err != nil {
				t.Fatal(err)
			}
			if how == "enable" {
				sw(t, svc, true)
			} else if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pa"}); err != nil {
				t.Fatal(err)
			}
			if got := ocrState(t, cfg); got != "disabled" {
				t.Errorf("the plugin the user switched off is %s", got)
			}
		})
	}
}

func TestExportNamesWhatAnEarlierOneLeft(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	dir, out := filepath.Join(cfg, "kaiki", "plugins", "ocr"), filepath.Join(t.TempDir(), "mine")
	mustWriteFile(t, filepath.Join(dir, "plugin.json"), panelPlugin)
	mustWriteFile(t, filepath.Join(dir, "Panel.qml"), "Item {}")
	mustWriteFile(t, filepath.Join(out, "plugins", "ocr", "Helper.qml"), "old")
	rep, err := svc.ExportPack(t.Context(), deploy.PackExportOptions{Output: out})
	if err != nil || len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], "plugins/ocr/Helper.qml") {
		t.Errorf("notes = %q, %v", rep.Notes, err)
	}
	mustWriteFile(t, filepath.Join(dir, "plugin.json"), ocrPlugin)
	rep, err = svc.ExportPack(t.Context(), deploy.PackExportOptions{Output: out})
	if err != nil || len(rep.Notes) != 3 || !strings.Contains(rep.Notes[0], "does not apply") {
		t.Errorf("notes = %q, %v", rep.Notes, err)
	}
}

func TestRollbackOfAPluginWithAPanel(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	files := map[string]string{"plugins/ocr/plugin.json": panelPlugin, "plugins/ocr/Panel.qml": "one", "plugins/ocr/Aside.qml": "one"}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "jp", files)})
	dir := filepath.Join(cfg, "kaiki", "plugins", "ocr")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "jp", map[string]string{
		"plugins/ocr/plugin.json": `{"api": 2, "name": "OCR", "panel": {"file": "Main.qml"}}`, "plugins/ocr/Main.qml": "two",
	})})
	assertMissing(t, filepath.Join(dir, "Panel.qml"))
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := ocrState(t, cfg); got != "enabled" {
		t.Errorf("after the rollback: %s", got)
	}
	for _, name := range []string{"Panel.qml", "Aside.qml"} {
		if got := readStr(t, filepath.Join(dir, name)); got != "one" {
			t.Errorf("%s = %q", name, got)
		}
	}
	assertMissing(t, filepath.Join(dir, "Main.qml"))
}
