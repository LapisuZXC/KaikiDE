package deploy_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

const defaultHyprlandLua = `local keybindCtx = { mod = "SUPER", terminal = terminal }
-- loads keybinds/*.lua and user.d/*.lua
`

const windowsLua = `local k = ...
hl.bind(k.mod .. " + Q", hl.dsp.window.close(), { description = "[Windows] Close active window" })
hl.bind(k.mod .. " + J", hl.dsp.layout("togglesplit"), { description = "[Windows] Toggle split direction" })
for _, dir in ipairs({ "left", "right" }) do
	hl.bind(k.mod .. " + " .. dir, hl.dsp.focus({ direction = dir }), { description = "[Windows|Focus] Focus " .. dir })
end
-- hl.bind("SUPER + P", hl.dsp.exec_cmd("old"), { description = "commented out" })
--[[ hl.bind("SUPER + U", hl.dsp.exec_cmd("old"), { description = "in a block comment" }) ]]
hl.bind(k.mod .. " + SHIFT + O", hl.dsp.exec_cmd([[echo "hl.bind(\"SUPER + Y\")"]]),
	{ description = "[Apps] Notes, with a ) in it" })
`

func conflictKeys(conflicts []deploy.BindConflict) string {
	keys := make([]string, len(conflicts))
	for i, c := range conflicts {
		keys[i] = c.Keys + "@" + c.File
	}
	return strings.Join(keys, " ")
}

// A pack's Hyprland file may bind a key the user's config already binds;
// Hyprland then runs both, so the plan warns about each such key.
func TestPackPlanWarnsAboutKeybindConflicts(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	hypr := filepath.Join(cfg, "hypr")
	mustWriteFile(t, filepath.Join(hypr, "hyprland.lua"), defaultHyprlandLua)
	mustWriteFile(t, filepath.Join(hypr, "keybinds", "windows.lua"), windowsLua)
	mustWriteFile(t, filepath.Join(hypr, "user.lua"), "local mainMod = \"ALT\"\nhl.bind(mainMod .. \" + O\", hl.dsp.exec_cmd(\"obsidian\"))\nhl.bind('super+shift+x', f)\n")
	pack := v2Pack(t, "kaiki-jp", map[string]string{"wm/hypr/user.d/jp.lua": `
hl.bind("SUPER + J", hl.dsp.exec_cmd(ocr("jpn", 6)), { description = "[Japanese] OCR area" })
hl.bind("shift + super + o", hl.dsp.exec_cmd(ocr("jpn_vert", 5)), { description = "[Japanese] OCR vertical" })
hl.bind("ALT+O", f)
hl.bind("SUPER + SHIFT + X", f)
hl.bind("SUPER + P", f)
hl.bind("SUPER + U", f)
hl.bind("SUPER + Y", f)
hl.bind("SUPER + left", f)
hl.bind(someVar .. " + Q", f)
`})

	rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	want := "ALT+O@user.lua SUPER+J@keybinds/windows.lua SUPER+SHIFT+O@keybinds/windows.lua SUPER+SHIFT+X@user.lua"
	if got := conflictKeys(rep.BindConflicts); got != want {
		t.Fatalf("conflicts = %q\nwant        %q\n%+v", got, want, rep.BindConflicts)
	}
	if c := rep.BindConflicts[1]; c.Description != "[Windows] Toggle split direction" || c.PackFile != "wm/hypr/user.d/jp.lua" {
		t.Errorf("SUPER+J conflict = %+v", c)
	}
	if c := rep.BindConflicts[2]; c.Description != "[Apps] Notes, with a ) in it" {
		t.Errorf("SUPER+SHIFT+O conflict = %+v", c)
	}

	// A warning, not a refusal: the pack applies, and applying it again does
	// not report the pack's own installed file as a conflict.
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	again := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if got := conflictKeys(again.BindConflicts); got != want {
		t.Errorf("conflicts on re-apply = %q, want %q", got, want)
	}

	if rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true, Modules: []string{"packages"}}); len(rep.BindConflicts) != 0 {
		t.Errorf("conflicts without the wm module = %+v", rep.BindConflicts)
	}
}

// The key string of a pack is printed in the plan, so one that carries
// anything but key names never reaches it; nor does a control character from
// a description in the user's own files.
func TestPackKeybindConflictsPrintOnlyKeyNames(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	mustWriteFile(t, filepath.Join(cfg, "hypr", "user.lua"),
		"hl.bind(\"SUPER + \\27[2J\", f)\nhl.bind(\"SUPER + K\", f, { description = \"a\\tb\x1b[31mred\" })\nhl.bind(\"CTRL + SUPER + XF86AudioPlay\", f)\nhl.bind(\"SUPER + mouse:272\", f)\n")
	pack := v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": "hl.bind(\"SUPER + \\27[2J\", f)\nhl.bind(\"SUPER + \x1b[2J\", f)\nhl.bind(\"SUPER + K\", f)\nhl.bind(\"CONTROL + WIN + xf86audioplay\", f)\nhl.bind(\"SUPER + mouse:272\", f)\n"})

	rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if got, want := conflictKeys(rep.BindConflicts), "SUPER+CTRL+xf86audioplay@user.lua SUPER+K@user.lua SUPER+mouse:272@user.lua"; got != want {
		t.Fatalf("conflicts = %q, want %q", got, want)
	}
	if d := rep.BindConflicts[1].Description; d != "a\\tb[31mred" {
		t.Errorf("description = %q", d)
	}
}

// Without a Hyprland config there is nothing to compare with.
func TestPackKeybindConflictsWithoutHyprConfig(t *testing.T) {
	t.Parallel()
	svc, _ := packV2Home(t)
	pack := v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": `hl.bind("SUPER + K", f)`})
	if rep := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true}); len(rep.BindConflicts) != 0 {
		t.Errorf("conflicts = %+v", rep.BindConflicts)
	}
}
