package deploy_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
)

// The tests of this file have the records and the disk disagree, or give one path
// two records. What is on the disk has to win.

func TestReplacedEditStaysTheUsers(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{"apps/templates/a.tmpl", "wm/hypr/user.d/a.lua"} {
		for _, then := range []string{"apply", "remove"} {
			t.Run(filepath.Base(rel)+" "+then, func(t *testing.T) {
				t.Parallel()
				svc, cfg := packV2Home(t)
				path := filepath.Join(cfg, "kaiki", "templates", "a.tmpl")
				if strings.HasSuffix(rel, ".lua") {
					path = filepath.Join(cfg, "hypr", "user.d", "a.lua")
				}
				packVersion(t, svc, map[string]string{rel: "one"}, deploy.PackOptions{})
				mustWriteFile(t, path, "MY EDIT")
				packVersion(t, svc, map[string]string{rel: "two"}, deploy.PackOptions{ReplaceEdited: []string{"all"}})
				rollback(t, svc, "")
				if got := readStr(t, path); got != "MY EDIT" {
					t.Fatalf("after the rollback: %q", got)
				}
				if then == "apply" {
					packVersion(t, svc, map[string]string{rel: "two"}, deploy.PackOptions{})
					if got := readStr(t, path); got != "MY EDIT" {
						t.Errorf("the next apply took the edit for KaikiDE's: %q", got)
					}
				} else {
					removePack(t, svc, "p")
				}
				rollbackAll(t, svc, false)
				if !holds(t, filepath.Dir(cfg), "MY EDIT") {
					t.Error("the edit is nowhere outside the snapshots")
				}
			})
		}
	}
}

// holds looks for a file with that content outside the snapshots.
func holds(t *testing.T, home, content string) bool {
	t.Helper()
	found, root := false, os.DirFS(home)
	if err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || strings.Contains(path, "deploy/backups") {
			return err
		}
		raw, err := fs.ReadFile(root, path)
		found = found || string(raw) == content
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return found
}

func TestRollbackAllKeepsAnEditOfASwitchedOffFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "sh.lua")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pa", map[string]string{"wm/hypr/user.d/sh.lua": "a"})})
	switchPack(t, svc, "pa", false)
	mustWriteFile(t, lua+".off", "MY EDIT")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", map[string]string{"wm/hypr/user.d/sh.lua": "b"}), TakeOver: true})
	rollbackAll(t, svc, false)
	assertMissing(t, lua)
	if got := readStr(t, lua+".off"); got != "MY EDIT" {
		t.Errorf("sh.lua.off = %q", got)
	}
}

const psPlugin = `{"api": 1, "name": "ps", "bar": [{"id": "go", "icon": "x", "run": ["true"]}]}`

func TestDroppedPluginGoesBackSwitchedOff(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	with := map[string]string{"plugins/ps/plugin.json": psPlugin, "wm/hypr/user.d/x.lua": "x"}
	without := map[string]string{"wm/hypr/user.d/x.lua": "x"}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pa", map[string]string{"plugins/ps/plugin.json": psPlugin})})
	switchPack(t, svc, "pa", false)
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", with), TakeOver: true})
	if !barHas(t, cfg, "ps") {
		t.Fatal("the plugin of the enabled pack does not run")
	}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", without)})
	if barHas(t, cfg, "ps") {
		t.Error("the plugin of a disabled pack runs")
	}
}

func TestDroppedPluginIsForgotten(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	with := map[string]string{"plugins/ps/plugin.json": psPlugin, "wm/hypr/user.d/x.lua": "x"}
	packVersion(t, svc, with, deploy.PackOptions{})
	switchPack(t, svc, "p", false)
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/x.lua": "x"}, deploy.PackOptions{})
	packVersion(t, svc, with, deploy.PackOptions{})
	if barHas(t, cfg, "ps") {
		t.Error("the plugin runs although the pack is disabled")
	}
	switchPack(t, svc, "p", true)
	if !barHas(t, cfg, "ps") {
		t.Error("the plugin stayed off when the pack was enabled")
	}
}

func TestRollbackBringsHypridleBack(t *testing.T) {
	t.Parallel()
	for _, users := range []string{"", "# USER\n"} {
		for _, how := range []string{"drop", "remove"} {
			t.Run(how+" over "+strings.TrimSpace(users), func(t *testing.T) {
				t.Parallel()
				svc, cfg := packV2Home(t)
				path := filepath.Join(cfg, "hypr", "hypridle.conf")
				if users != "" {
					mustWriteFile(t, path, users)
				}
				packVersion(t, svc, map[string]string{"wm/hypridle.conf": "# pack\n", "wm/ui.json": "{}"}, deploy.PackOptions{})
				if how == "drop" {
					packVersion(t, svc, map[string]string{"wm/ui.json": "{}"}, deploy.PackOptions{})
				} else {
					removePack(t, svc, "p")
				}
				rollback(t, svc, "")
				if got := readStr(t, path); got != "# pack\n" {
					t.Errorf("hypridle.conf = %q", got)
				}
			})
		}
	}
}

// cutInConfig leaves v2 of a config directory half written.
func cutInConfig(t *testing.T, svc *deploy.Service, cfg string) (dir string, v2 map[string]string) {
	t.Helper()
	dir = filepath.Join(cfg, "foo")
	packVersion(t, svc, map[string]string{"config/foo/a": "one", "config/foo/sub/b": "one"}, deploy.PackOptions{})
	v2 = map[string]string{"config/foo/a": "two", "config/foo/sub/b": "two", "config/foo/c": "two"}
	svc.BeforeStage(failAt("others"))
	_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", v2)})
	svc.BeforeStage(nil)
	if !errors.Is(err, errKilled) {
		t.Fatalf("the run was not cut short: %v", err)
	}
	return dir, v2
}

func TestFinishingAConfigDirectoryPastLeftovers(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	dir, v2 := cutInConfig(t, svc, cfg)
	ours, users, old := filepath.Join(dir, ".a.kaiki-tmp-0123456789abcdef"), filepath.Join(dir, ".a.kaiki-tmp-fedcba9876543210"), filepath.Join(dir, ".a123456")
	mustWriteFile(t, ours, "tw")
	mustWriteFile(t, users, "the user's")
	mustWriteFile(t, old, "tw")
	rep := packVersion(t, svc, v2, deploy.PackOptions{})
	if len(rep.ConfigSkipped) != 0 {
		t.Errorf("skipped %+v", rep.ConfigSkipped)
	}
	for _, rel := range []string{"a", "sub/b", "c"} {
		if got := readStr(t, filepath.Join(dir, rel)); got != "two" {
			t.Errorf("%s = %q, a mixed config", rel, got)
		}
	}
	assertMissing(t, ours)
	if got := readStr(t, users); got != "the user's" {
		t.Errorf("the look-alike = %q", got)
	}
	if got := readStr(t, old); got != "tw" {
		t.Errorf("a file nothing proves to be KaikiDE's = %q", got)
	}
}

func TestFinishingAConfigDirectorySparesANewFileOfTheUser(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	packVersion(t, svc, map[string]string{"config/foo/a": "one"}, deploy.PackOptions{})
	mustWriteFile(t, filepath.Join(cfg, "foo", "c"), "MINE")
	packVersion(t, svc, map[string]string{"config/foo/a": "two", "config/foo/c": "two"}, deploy.PackOptions{})
	if got := readStr(t, filepath.Join(cfg, "foo", "c")); got != "MINE" {
		t.Errorf("c = %q", got)
	}
}

func TestSwitchGoesByTheDisk(t *testing.T) {
	t.Parallel()
	files := map[string]string{"wm/hypr/user.d/a.lua": "a"}
	setup := func(t *testing.T, on bool) (*deploy.Service, string) {
		t.Helper()
		svc, cfg := packV2Home(t)
		lua := filepath.Join(cfg, "hypr", "user.d", "a.lua")
		packVersion(t, svc, files, deploy.PackOptions{})
		from, to := lua, lua+".off"
		if !on {
			switchPack(t, svc, "p", false)
			from, to = to, from
		}
		if err := os.Rename(from, to); err != nil { // a dotfiles tool
			t.Fatal(err)
		}
		return svc, lua
	}
	t.Run("disable", func(t *testing.T) {
		t.Parallel()
		svc, lua := setup(t, false)
		if p := packs(t, svc)[0]; !slices.Equal(p.Loaded, []string{lua}) {
			t.Errorf("list = %+v", p)
		}
		if rep := switchPack(t, svc, "p", false); rep.Unchanged {
			t.Error("called disabled already while Hyprland loads the file")
		}
		assertMissing(t, lua)
		if p := packs(t, svc)[0]; len(p.Loaded) != 0 {
			t.Errorf("list = %+v", p)
		}
		rollback(t, svc, "")
		assertMissing(t, lua+".off")
	})
	t.Run("enable", func(t *testing.T) {
		t.Parallel()
		svc, lua := setup(t, true)
		if p := packs(t, svc)[0]; !slices.Equal(p.SwitchedOff, []string{lua + ".off"}) {
			t.Errorf("list = %+v", p)
		}
		if rep := switchPack(t, svc, "p", true); rep.Unchanged {
			t.Error("called enabled already while the file is off")
		}
		assertMissing(t, lua+".off")
	})
	for _, on := range []bool{true, false} {
		t.Run("apply", func(t *testing.T) {
			t.Parallel()
			svc, lua := setup(t, on)
			here, gone := lua, lua+".off"
			if on {
				here, gone = gone, here
			}
			rep := packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "b"}, deploy.PackOptions{})
			if got := readStr(t, here); got != "b" {
				t.Errorf("%s = %q", here, got)
			}
			assertMissing(t, gone)
			if !slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, "stays so") }) {
				t.Errorf("notes = %q", rep.Notes)
			}
		})
	}
}

func TestRollbackFindsARenamedFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "a.lua")
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "a"}, deploy.PackOptions{})
	if err := os.Rename(lua, lua+".off"); err != nil {
		t.Fatal(err)
	}
	rollback(t, svc, "")
	assertMissing(t, lua)
	assertMissing(t, lua+".off")
}

// The run that is undone found the file as it is and wrote nothing, so the file
// must not come back beside the one the user has renamed.
func TestRollbackMakesNoSecondCopyOfARenamedFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua, files := filepath.Join(cfg, "hypr", "user.d", "a.lua"), map[string]string{"wm/hypr/user.d/a.lua": "a"}
	stages := applyStages()
	svc.BeforeStage(failAt(stages[len(stages)-1]))
	_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", files)})
	svc.BeforeStage(nil)
	if !errors.Is(err, errKilled) {
		t.Fatalf("the run was not cut short: %v", err)
	}
	packVersion(t, svc, files, deploy.PackOptions{})
	if err := os.Rename(lua, lua+".off"); err != nil {
		t.Fatal(err)
	}
	rollback(t, svc, "")
	if _, err := os.Stat(lua); err == nil {
		assertMissing(t, lua+".off")
	}
	rollbackAll(t, svc, false)
	assertMissing(t, lua)
	assertMissing(t, lua+".off")
}

func TestRenamedFileIsNoBindConflictWithItself(t *testing.T) {
	t.Parallel()
	svc, _ := packV2Home(t)
	bind := `hl.bind("SUPER + J", hl.dsp.exec_cmd("x"), { description = "Jisho" })` + "\n"
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/jp.lua": bind}, deploy.PackOptions{})
	rep := packVersion(t, svc, map[string]string{"wm/hypr/user.d/japanese.lua": bind}, deploy.PackOptions{})
	if len(rep.BindConflicts) != 0 {
		t.Errorf("conflicts = %+v", rep.BindConflicts)
	}
	other := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "q", map[string]string{"wm/hypr/user.d/q.lua": bind}), DryRun: true})
	if len(other.BindConflicts) != 1 {
		t.Errorf("another pack's bind: %+v", other.BindConflicts)
	}
}

func TestApplyOfOneModuleLeavesAnotherUnfinished(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	_, v2 := cutInConfig(t, svc, cfg)
	v2["wm/hypr/user.d/x.lua"] = "x"
	packVersion(t, svc, v2, deploy.PackOptions{Modules: []string{deploy.PackModuleWM}})
	if p := packs(t, svc)[0]; p.Status != "pending" {
		t.Errorf("a half-written config is called %s", p.Status)
	}
	packVersion(t, svc, v2, deploy.PackOptions{})
	if p := packs(t, svc)[0]; p.Status != "installed" {
		t.Errorf("status = %s", p.Status)
	}
}

// The user's file that a pack was about to replace is not KaikiDE's, although an
// unfinished receipt expects it there.
func TestUnfinishedApplyLeavesTheUsersFileTheUsers(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "a.lua")
	mustWriteFile(t, lua, "MINE")
	svc.BeforeStage(failAt("files"))
	_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.d/a.lua": "p"})})
	svc.BeforeStage(nil)
	if !errors.Is(err, errKilled) {
		t.Fatalf("the run was not cut short: %v", err)
	}
	switchPack(t, svc, "p", false)
	removePack(t, svc, "p")
	rollbackAll(t, svc, false)
	if !holds(t, filepath.Dir(cfg), "MINE") {
		t.Error("the user's file is nowhere outside the snapshots")
	}
}

func TestUndoingAnUnfinishedRemovalSwitchesThePluginOffAgain(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	packVersion(t, svc, map[string]string{"plugins/ps/plugin.json": psPlugin}, deploy.PackOptions{})
	switchPack(t, svc, "p", false)
	svc.BeforeStage(failAt("record"))
	_, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "p"})
	svc.BeforeStage(nil)
	if !errors.Is(err, errKilled) {
		t.Fatalf("the removal was not cut short: %v", err)
	}
	rollback(t, svc, "")
	if barHas(t, cfg, "ps") {
		t.Error("the plugin of a disabled pack runs")
	}
}

// A change in the settings hub has KaikiDE write hypridle.conf anew, which is no
// edit of the user's that a rollback would have to keep.
func TestRollbackReplacesAGeneratedHypridle(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	path := filepath.Join(cfg, "hypr", "hypridle.conf")
	mustWriteFile(t, path, "# USER\n")
	packVersion(t, svc, map[string]string{"wm/hypridle.conf": "# pack\n"}, deploy.PackOptions{})
	mustWriteFile(t, path, hypridle.Marker+"\n")
	rollback(t, svc, "")
	if got := readStr(t, path); got != "# USER\n" {
		t.Errorf("hypridle.conf = %q", got)
	}
}

// A plugin that is off because of a pack is on record there, however often the
// run that hands it back is cut short. Otherwise it looks like the user's doing
// and stays off for good.
func TestAPluginHandedBackIsOffOnRecord(t *testing.T) {
	t.Parallel()
	ps := map[string]string{"plugins/ps/plugin.json": psPlugin, "wm/hypr/user.d/x.lua": "x"}
	check := func(t *testing.T, svc *deploy.Service, cfg string) {
		t.Helper()
		if f := mustReceipt(t, cfg, "pa").Files[0]; !f.Off || barHas(t, cfg, "ps") {
			t.Errorf("off on record: %v, runs: %v", f.Off, barHas(t, cfg, "ps"))
		}
		switchPack(t, svc, "pa", true)
		if !barHas(t, cfg, "ps") {
			t.Error("the plugin stayed off when the pack was enabled")
		}
	}
	first := func(t *testing.T) (*deploy.Service, string) {
		t.Helper()
		svc, cfg := packV2Home(t)
		applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pa", map[string]string{"plugins/ps/plugin.json": psPlugin})})
		return svc, cfg
	}
	for _, stage := range applyStages() {
		t.Run("upgrade after "+stage, func(t *testing.T) {
			t.Parallel()
			svc, cfg := first(t)
			switchPack(t, svc, "pa", false)
			svc.BeforeStage(failAt(stage))
			_, _ = svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "pb", ps), TakeOver: true})
			svc.BeforeStage(nil)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", map[string]string{"wm/hypr/user.d/x.lua": "x"}), TakeOver: true})
			check(t, svc, cfg)
		})
		t.Run("drop after "+stage, func(t *testing.T) {
			t.Parallel()
			svc, cfg := first(t)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", ps), TakeOver: true})
			switchPack(t, svc, "pa", false)
			without := deploy.PackOptions{Path: v2Pack(t, "pb", map[string]string{"wm/hypr/user.d/x.lua": "x"})}
			svc.BeforeStage(failAt(stage))
			_, _ = svc.ApplyPack(t.Context(), without)
			svc.BeforeStage(nil)
			applyPack(t, svc, without)
			check(t, svc, cfg)
		})
	}
	for _, stage := range removeStages() {
		t.Run("removal after "+stage, func(t *testing.T) {
			t.Parallel()
			svc, cfg := first(t)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", ps), TakeOver: true})
			switchPack(t, svc, "pa", false)
			svc.BeforeStage(failAt(stage))
			_, _ = svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pb"})
			svc.BeforeStage(nil)
			_, _ = svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "pb"})
			check(t, svc, cfg)
		})
	}
}

// An unfinished receipt expects the user's file where the pack was about to
// write. That does not make it KaikiDE's, whoever puts it back or renames it.
func TestLedgerNeverLearnsTheUsersOriginal(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/a.lua"
	for _, how := range []string{"switch", "hand back"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			lua := filepath.Join(cfg, "hypr", "user.d", "a.lua")
			mustWriteFile(t, lua, "MINE")
			svc.BeforeStage(failAt("files"))
			_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "pa", map[string]string{rel: "a"})})
			svc.BeforeStage(nil)
			if !errors.Is(err, errKilled) {
				t.Fatalf("the run was not cut short: %v", err)
			}
			at := lua
			if how == "switch" {
				switchPack(t, svc, "pa", false)
				at += ".off"
			} else {
				applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "pb", map[string]string{rel: "b"}), TakeOver: true})
				removePack(t, svc, "pb")
			}
			if got := readStr(t, at); got != "MINE" {
				t.Fatalf("%s = %q", at, got)
			}
			ledger := filepath.Join(filepath.Dir(cfg), ".local", "state", "kaiki", "written.json")
			if writeguard.New(ledger, nil).Recorded(at) {
				t.Error("the user's file is on record as KaikiDE's")
			}
		})
	}
}
