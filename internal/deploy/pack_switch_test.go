package deploy_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func switchPack(t *testing.T, svc *deploy.Service, name string, on bool) deploy.SwitchReport {
	t.Helper()
	rep, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: name, On: on})
	if err != nil {
		t.Fatalf("SwitchPack(%q, %v): %v", name, on, err)
	}
	return rep
}

func switchStages() []string {
	return []string{"", "snapshot", "open", "files", "plugins", "record", "close"}
}

const switchPlugin = `{"api": 1, "name": "OCR", "bar": [{"id": "go", "icon": "x", "run": ["true"]}]}`

func barHas(t *testing.T, cfg, name string) bool {
	t.Helper()
	return strings.Contains(readStr(t, filepath.Join(cfg, "kaiki", "generated", "waybar-plugins.jsonc")), name)
}

func TestDisableTakesOnlyTheActiveCode(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home, lua := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d", "jp.lua")
	applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
	on := userTree(t, home)

	plan, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "jp", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	assertTree(t, "a dry run", userTree(t, home), on)
	rep := switchPack(t, svc, "jp", false)
	want := userTree(t, home)
	if len(plan.Actions) != 2 || len(rep.Actions) != 2 || len(plan.InForce) != len(rep.InForce) || !rep.Session {
		t.Errorf("plan = %+v\nrun = %+v", plan, rep)
	}
	assertMissing(t, lua)
	if got := readStr(t, lua+".off"); got != "-- jp\n" || barHas(t, cfg, "ocr") {
		t.Errorf("jp.lua.off = %q, the button is there: %v", got, barHas(t, cfg, "ocr"))
	}
	delete(on, ".config/hypr/user.d/jp.lua")
	on[".config/hypr/user.d/jp.lua.off"], on[".config/kaiki/plugins.json"] = "-- jp\n", want[".config/kaiki/plugins.json"]
	assertTree(t, "disabled", want, on)
	said := ""
	for _, f := range rep.InForce {
		said += f.Path + ": " + f.Does + "\n"
	}
	for _, part := range []string{filepath.Join(cfg, "hypr", "user.lua") + ": Hyprland runs it", filepath.Join(cfg, "fcitx5") + ": the app", "themes, wallpapers", "package names"} {
		if !strings.Contains(said, part) {
			t.Errorf("in force lacks %q:\n%s", part, said)
		}
	}
	if list := packs(t, svc); len(list) != 1 || list[0].Enabled || list[0].Status != "installed" {
		t.Errorf("list = %+v", list)
	}
	again := switchPack(t, svc, "jp", false)
	if !again.Unchanged || again.SnapshotID != "" {
		t.Errorf("disabled twice = %+v", again)
	}

	if rep := switchPack(t, svc, "jp", true); len(rep.Actions) != 2 || len(rep.InForce) != 0 {
		t.Errorf("enable = %+v", rep)
	}
	delete(on, ".config/hypr/user.d/jp.lua.off")
	delete(on, ".config/kaiki/plugins.json")
	on[".config/hypr/user.d/jp.lua"] = "-- jp\n"
	assertTree(t, "enabled", userTree(t, home), on)
	if !barHas(t, cfg, "ocr") {
		t.Error("the button did not come back")
	}
	rollback(t, svc, "")
	assertTree(t, "after undoing the enable", userTree(t, home), want)
	rollback(t, svc, "")
	assertTree(t, "after undoing the disable", userTree(t, home), on)
	if list := packs(t, svc); !list[0].Enabled || !barHas(t, cfg, "ocr") {
		t.Errorf("list = %+v", list)
	}
}

func TestSwitchKeepsWhatTheUserDid(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "jp.lua")
	applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
	mustWriteFile(t, lua, "-- edit 1\n")
	switchPack(t, svc, "jp", false)
	if got := readStr(t, lua+".off"); got != "-- edit 1\n" {
		t.Errorf("off = %q", got)
	}
	mustWriteFile(t, lua+".off", "-- edit 2\n")
	switchPack(t, svc, "jp", true)
	mustWriteFile(t, lua, readStr(t, lua)+"-- edit 3\n")
	rollback(t, svc, "") // of the enable
	if got := readStr(t, lua+".off"); got != "-- edit 2\n-- edit 3\n" {
		t.Errorf("off after the rollback = %q", got)
	}
	rollback(t, svc, "") // of the disable
	if got := readStr(t, lua); got != "-- edit 2\n-- edit 3\n" {
		t.Errorf("on after the rollback = %q", got)
	}

	// A link stays one, and a file the user deleted is not missed.
	mine := filepath.Join(filepath.Dir(cfg), "mine.lua")
	mustWriteFile(t, mine, "-- mine\n")
	if err := errors.Join(os.Remove(lua), os.Symlink(mine, lua)); err != nil {
		t.Fatal(err)
	}
	switchPack(t, svc, "jp", false)
	switchPack(t, svc, "jp", true)
	if to, err := os.Readlink(lua); err != nil || to != mine {
		t.Errorf("link = %q, %v", to, err)
	}
	if err := os.Remove(lua); err != nil {
		t.Fatal(err)
	}
	switchPack(t, svc, "jp", false)
	switchPack(t, svc, "jp", true)
	assertMissing(t, lua)
	assertMissing(t, lua+".off")
}

func TestSwitchStopsAtAFileInTheWay(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home, lua := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d", "jp.lua")
	applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
	check := func(on bool, path string) {
		t.Helper()
		mustWriteFile(t, path, "-- new\n")
		before := userTree(t, home)
		for _, dryRun := range []bool{true, false} {
			_, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "jp", On: on, DryRun: dryRun})
			if !errors.Is(err, deploy.ErrInTheWay) || !strings.Contains(err.Error(), path) {
				t.Errorf("switch to %v = %v", on, err)
			}
		}
		assertTree(t, "refused", userTree(t, home), before)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	check(false, lua+".off")
	switchPack(t, svc, "jp", false)
	check(true, lua)
	mustWriteFile(t, lua, "-- new\n")
	before := userTree(t, home)
	if _, err := svc.Rollback(t.Context(), deploy.RollbackOptions{}); !errors.Is(err, deploy.ErrInTheWay) {
		t.Errorf("Rollback = %v", err)
	}
	assertTree(t, "refused", userTree(t, home), before)
	// Disabled again, the new file is the user's and not the pack's.
	if rep := switchPack(t, svc, "jp", false); !rep.Unchanged {
		t.Errorf("disable = %+v", rep)
	}
}

func TestSwitchLeavesThePluginsTheUserSwitched(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	settings := filepath.Join(cfg, "kaiki", "plugins.json")
	pack := v2Pack(t, "p", map[string]string{"plugins/a/plugin.json": switchPlugin, "plugins/b/plugin.json": switchPlugin})
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	mustWriteFile(t, settings, `{"disabled": ["a", "other"]}`)
	switchPack(t, svc, "p", false)
	if got := strings.Join(strings.Fields(readStr(t, settings)), ""); got != `{"disabled":["a","b","other"]}` {
		t.Errorf("disabled = %s", got)
	}
	mustWriteFile(t, settings, `{"disabled": ["a", "b"]}`) // meanwhile the user switched other on
	switchPack(t, svc, "p", true)
	if got := strings.Join(strings.Fields(readStr(t, settings)), ""); got != `{"disabled":["a"]}` {
		t.Errorf("enabled = %s", got)
	}
}

func TestRollbackSwitchesOnlyItsOwnPack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	for _, name := range []string{"one", "two"} {
		applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, name, map[string]string{"plugins/" + name + "/plugin.json": switchPlugin, "wm/hypr/user.d/" + name + ".lua": name})})
	}
	first := switchPack(t, svc, "one", false)
	switchPack(t, svc, "two", false)
	rollback(t, svc, first.SnapshotID)
	if got := strings.Join(strings.Fields(readStr(t, filepath.Join(cfg, "kaiki", "plugins.json"))), ""); got != `{"disabled":["two"]}` {
		t.Errorf("disabled = %s", got)
	}
	if !barHas(t, cfg, "one") || barHas(t, cfg, "two") {
		t.Error("the bar does not match")
	}
	readStr(t, filepath.Join(cfg, "hypr", "user.d", "one.lua"))
	readStr(t, filepath.Join(cfg, "hypr", "user.d", "two.lua.off"))
}

func TestApplyOverADisabledPackKeepsItOff(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home, dir := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d")
	files := map[string]string{"wm/hypr/user.d/p.lua": "one", "wm/anim.json": "one", "plugins/a/plugin.json": switchPlugin}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", files)})
	switchPack(t, svc, "p", false)
	before := userTree(t, home)
	files["wm/hypr/user.d/p.lua"], files["wm/anim.json"], files["wm/hypr/user.d/new.lua"], files["plugins/b/plugin.json"] = "two", "two", "new", switchPlugin
	pack := v2Pack(t, "p", files)

	mustWriteFile(t, filepath.Join(dir, "new.lua.off"), "mine")
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: pack}); !errors.Is(err, deploy.ErrInTheWay) {
		t.Errorf("ApplyPack = %v", err)
	}
	if err := os.Remove(filepath.Join(dir, "new.lua.off")); err != nil {
		t.Fatal(err)
	}
	rep := applyPack(t, svc, deploy.PackOptions{Path: pack})
	if !rep.Disabled || slices.ContainsFunc(rep.Plugins, func(p deploy.PluginPlan) bool { return !p.Disabled }) {
		t.Errorf("report = %+v", rep)
	}
	assertMissing(t, filepath.Join(dir, "p.lua"))
	assertMissing(t, filepath.Join(dir, "new.lua"))
	if a, b, c := readStr(t, filepath.Join(dir, "p.lua.off")), readStr(t, filepath.Join(dir, "new.lua.off")), readStr(t, filepath.Join(cfg, "kaiki", "anim.json")); a != "two" || b != "new" || c != "two" {
		t.Errorf("files = %q, %q, %q", a, b, c)
	}
	if barHas(t, cfg, `"custom/`) && (barHas(t, cfg, "a:go") || barHas(t, cfg, "b:go")) {
		t.Error("a plugin of the disabled pack is on")
	}
	if list := packs(t, svc); list[0].Enabled {
		t.Error("the apply switched the pack on")
	}
	rollback(t, svc, "")
	assertTree(t, "after undoing the apply", userTree(t, home), before)
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	switchPack(t, svc, "p", true)
	if a, b := readStr(t, filepath.Join(dir, "p.lua")), readStr(t, filepath.Join(dir, "new.lua")); a != "two" || b != "new" {
		t.Errorf("enabled files = %q, %q", a, b)
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "plugins.json"))
	// What was renamed is still known for the pack's: it needs no backup.
	taken := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "q", map[string]string{"wm/hypr/user.d/p.lua": "q"}), TakeOver: true})
	if len(taken.Backups) != 0 {
		t.Errorf("backups = %q", taken.Backups)
	}
}

func TestRemoveWorksOnADisabledPack(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		mine, edit, put string
		wantOn          string
		saved           bool
	}{
		"untouched":                   {},
		"with a file it replaced":     {mine: "mine", wantOn: "mine"},
		"edited":                      {edit: "edit", saved: true},
		"edited, replaced the user's": {mine: "mine", edit: "edit", wantOn: "mine", saved: true},
		"with a new file beside it":   {put: "new", wantOn: "new"},
		"with both":                   {mine: "mine", put: "new", wantOn: "new"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			home, lua := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d", "jp.lua")
			if tc.mine != "" {
				mustWriteFile(t, lua, tc.mine)
			}
			original := userTree(t, home)
			applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
			switchPack(t, svc, "jp", false)
			if tc.edit != "" {
				mustWriteFile(t, lua+".off", tc.edit)
			}
			if tc.put != "" {
				mustWriteFile(t, lua, tc.put)
				original[".config/hypr/user.d/jp.lua"], original[".config/hypr/user.d/"], original[".config/hypr/"] = tc.put, "", ""
			}
			before := userTree(t, home)
			rep := removePack(t, svc, "jp")
			assertTree(t, "removed", userTree(t, home), original)
			if tc.saved != (len(rep.Saved) == 1) || (tc.saved && readStr(t, rep.Saved[0].SavedAs) != tc.edit) {
				t.Errorf("saved = %+v", rep.Saved)
			}
			if tc.mine != "" && tc.put != "" && (len(rep.Kept) != 1 || readStr(t, rep.Kept[0].Prior) != "mine") {
				t.Errorf("kept = %+v", rep.Kept)
			}
			rollback(t, svc, "")
			assertTree(t, "after undoing the removal", userTree(t, home), before)
			if list := packs(t, svc); list[0].Enabled || barHas(t, cfg, "ocr") {
				t.Error("the pack came back switched on")
			}
			undone := rollbackAll(t, svc, false)
			if tc.edit != "" && tc.mine != "" {
				i := slices.IndexFunc(undone.Actions, func(a deploy.ActionResult) bool { return a.Path == lua+".off" })
				_, prior, _ := strings.Cut(undone.Actions[i].Detail, "from before the pack is ")
				if got := readStr(t, prior); got != "mine" {
					t.Errorf("the user's own version = %q", got)
				}
			}
			if tc.edit != "" {
				original[".config/hypr/user.d/jp.lua.off"], original[".config/hypr/user.d/"], original[".config/hypr/"] = tc.edit, "", ""
				delete(original, ".config/hypr/user.d/jp.lua")
			}
			assertTree(t, "after undoing everything", userTree(t, home), original)
		})
	}
}

func TestTakeOverFromADisabledPack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home, lua := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d", "x.lua")
	packOf := func(name string) string {
		return v2Pack(t, name, map[string]string{"wm/hypr/user.d/x.lua": name, "plugins/x/plugin.json": strings.ReplaceAll(switchPlugin, "OCR", name)})
	}
	applyPack(t, svc, deploy.PackOptions{Path: packOf("one")})
	switchPack(t, svc, "one", false)
	off := userTree(t, home)
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: packOf("two")}); !errors.Is(err, deploy.ErrPathOwned) {
		t.Errorf("ApplyPack = %v", err)
	}
	mustWriteFile(t, lua, "new")
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: packOf("two"), TakeOver: true}); !errors.Is(err, deploy.ErrInTheWay) {
		t.Errorf("ApplyPack = %v", err)
	}
	if err := os.Remove(lua); err != nil {
		t.Fatal(err)
	}
	applyPack(t, svc, deploy.PackOptions{Path: packOf("two"), TakeOver: true})
	assertMissing(t, lua+".off")
	if got := readStr(t, lua); got != "two" || !barHas(t, cfg, "go") {
		t.Errorf("x.lua = %q", got)
	}
	taken := userTree(t, home)
	for _, stage := range []string{"files", "clear", "close"} {
		rollback(t, svc, "")
		svc.BeforeStage(failAt(stage))
		_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: packOf("two"), TakeOver: true})
		svc.BeforeStage(nil)
		if !errors.Is(err, errKilled) || !strings.Contains(err.Error(), "--snapshot=") {
			t.Fatalf("ApplyPack = %v", err)
		}
		applyPack(t, svc, deploy.PackOptions{Path: packOf("two")})
		assertTree(t, "finished after "+stage, userTree(t, home), taken)
		rollback(t, svc, "")
	}
	rollback(t, svc, "")
	assertTree(t, "after undoing both runs", userTree(t, home), off)
	applyPack(t, svc, deploy.PackOptions{Path: packOf("two"), TakeOver: true})
	rollback(t, svc, "")
	assertTree(t, "after undoing the take-over", userTree(t, home), off)

	applyPack(t, svc, deploy.PackOptions{Path: packOf("two"), TakeOver: true})
	removePack(t, svc, "two")
	assertTree(t, "back with the disabled pack", userTree(t, home), off)
	switchPack(t, svc, "one", true)
	if got := readStr(t, lua); got != "one" || !barHas(t, cfg, "go") {
		t.Errorf("x.lua of the pack it went back to = %q", got)
	}
	rollback(t, svc, "")
	rollback(t, svc, "")
	assertTree(t, "after undoing the removal", userTree(t, home), taken)
	switchPack(t, svc, "one", true) // while two has its files
	removePack(t, svc, "two")
	if got := readStr(t, lua); got != "one" || !barHas(t, cfg, "go") {
		t.Errorf("x.lua = %q", got)
	}

	switchPack(t, svc, "one", false)
	assertMissing(t, lua)
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "two", map[string]string{"wm/anim.json": "two"})})
	switchPack(t, svc, "two", false)
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: packOf("two"), TakeOver: true}); !errors.Is(err, deploy.ErrPackDisabled) {
		t.Errorf("a disabled pack taking over = %v", err)
	}
}

func TestASwitchCutShort(t *testing.T) {
	t.Parallel()
	for _, on := range []bool{false, true} {
		for _, stage := range switchStages()[2:] {
			svc, cfg := packV2Home(t)
			home := filepath.Dir(cfg)
			applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
			trees := map[bool]map[string]string{true: userTree(t, home)}
			switchPack(t, svc, "jp", false)
			trees[false] = userTree(t, home)
			if !on {
				switchPack(t, svc, "jp", true)
			}
			cut := func() {
				t.Helper()
				svc.BeforeStage(failAt(stage))
				_, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "jp", On: on})
				svc.BeforeStage(nil)
				if !errors.Is(err, errKilled) || (stage != "open" && !strings.Contains(err.Error(), "--snapshot=")) {
					t.Fatalf("SwitchPack = %v", err)
				}
			}
			cut()
			if stage != "open" {
				_, applyErr := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: jpLike(t)})
				_, removeErr := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "jp"})
				if !errors.Is(applyErr, deploy.ErrSwitchPending) || !errors.Is(removeErr, deploy.ErrSwitchPending) {
					t.Errorf("%s: apply = %v, remove = %v", stage, applyErr, removeErr)
				}
			}
			rollback(t, svc, "")
			assertTree(t, stage+": undone", userTree(t, home), trees[!on])
			cut()
			switchPack(t, svc, "jp", on)
			assertTree(t, stage+": finished", userTree(t, home), trees[on])
			rollback(t, svc, "")
			assertTree(t, stage+": finished and undone", userTree(t, home), trees[!on])
			cut()
			switchPack(t, svc, "jp", !on)
			assertTree(t, stage+": turned round", userTree(t, home), trees[!on])
		}
	}
}

// The plan that finishes a switch must not call a file it still moves one that
// stays in use.
func TestPlanOfAnUnfinishedSwitchNamesNoFileItMoves(t *testing.T) {
	t.Parallel()
	svc, _ := packV2Home(t)
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{"wm/hypr/user.d/a.lua": "a"})})
	svc.BeforeStage(failAt("files"))
	if _, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "a"}); !errors.Is(err, errKilled) {
		t.Fatalf("the switch was not cut short: %v", err)
	}
	svc.BeforeStage(nil)
	plan, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "a", DryRun: true})
	if err != nil || len(plan.Actions) != 1 || len(plan.InForce) != 0 {
		t.Errorf("plan = %+v (%v)", plan, err)
	}
}
