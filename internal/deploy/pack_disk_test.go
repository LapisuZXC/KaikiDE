package deploy_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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

// age makes a file older than a write can take.
func age(t *testing.T, path string) {
	t.Helper()
	then := time.Now().Add(-time.Hour)
	if err := os.Chtimes(path, then, then); err != nil {
		t.Fatal(err)
	}
}

func TestFinishingAConfigDirectoryPastLeftovers(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	dir, v2 := cutInConfig(t, svc, cfg)
	ours, users, old := filepath.Join(dir, ".a.kaiki-tmp-0123456789abcdef"), filepath.Join(dir, ".a.kaiki-tmp-fedcba9876543210"), filepath.Join(dir, ".a123456")
	mustWriteFile(t, ours, "tw")
	mustWriteFile(t, users, "the user's")
	mustWriteFile(t, old, "tw")
	for _, path := range []string{ours, users, old} {
		age(t, path)
	}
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

// Pack b has taken s.lua over from the disabled a. The place where a's file stood
// is by now b's own or the user's, and finishing an apply must not clear it.
func TestFinishingKeepsWhatStandsWhereATakenFileWas(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/s.lua"
	for _, c := range []struct {
		name          string
		disabled      bool
		edit, on, off string
	}{
		{name: "edited", disabled: true, edit: "MY EDIT", off: "MY EDIT"},
		{name: "not edited", disabled: true, off: "b2"},
		{name: "of the user", edit: "MY EDIT", on: "b2", off: "MY EDIT"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			lua := filepath.Join(cfg, "hypr", "user.d", "s.lua")
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{rel: "a1"})})
			switchPack(t, svc, "a", false)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{rel: "b1"}), TakeOver: true})
			if c.disabled {
				switchPack(t, svc, "b", false)
			}
			if c.edit != "" {
				mustWriteFile(t, lua+".off", c.edit)
			}
			b2 := deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{rel: "b2"})}
			svc.BeforeStage(failAt("clear"))
			if _, err := svc.ApplyPack(t.Context(), b2); !errors.Is(err, errKilled) {
				t.Fatalf("the run was not cut short: %v", err)
			}
			svc.BeforeStage(nil)
			applyPack(t, svc, b2)
			if got := readStr(t, lua+".off"); got != c.off {
				t.Errorf("s.lua.off = %q, want %q", got, c.off)
			}
			if c.on != "" && readStr(t, lua) != c.on {
				t.Errorf("s.lua = %q, want %q", readStr(t, lua), c.on)
			}
			rollbackAll(t, svc, false)
			if c.edit != "" && !holds(t, filepath.Dir(cfg), c.edit) {
				t.Error("the edit is nowhere outside the snapshots")
			}
		})
	}
}

func TestTwoRollbacksAfterAHandRename(t *testing.T) {
	t.Parallel()
	for _, edit := range []string{"", "MY EDIT"} {
		for _, then := range []string{"disable", "apply", "remove", "nothing"} {
			t.Run(then+" "+edit, func(t *testing.T) {
				t.Parallel()
				svc, cfg := packV2Home(t)
				dir := filepath.Join(cfg, "hypr", "user.d")
				v2 := map[string]string{"wm/hypr/user.d/a.lua": "a2", "wm/hypr/user.d/n.lua": "n2"}
				packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "a1", "wm/hypr/user.d/s.lua": "s1"}, deploy.PackOptions{})
				packVersion(t, svc, v2, deploy.PackOptions{})
				if err := os.Rename(filepath.Join(dir, "a.lua"), filepath.Join(dir, "a.lua.off")); err != nil {
					t.Fatal(err)
				}
				want := "a1"
				if edit != "" {
					mustWriteFile(t, filepath.Join(dir, "a.lua.off"), edit)
					want = edit
				}
				switch then {
				case "disable":
					switchPack(t, svc, "p", false)
				case "apply":
					packVersion(t, svc, v2, deploy.PackOptions{})
				case "remove":
					removePack(t, svc, "p")
				}
				if then != "nothing" {
					rollback(t, svc, "")
				}
				rollback(t, svc, "")
				if got := readStr(t, filepath.Join(dir, "a.lua")); got != want {
					t.Errorf("a.lua = %q, want %q", got, want)
				}
				if got := readStr(t, filepath.Join(dir, "s.lua")); got != "s1" {
					t.Errorf("s.lua = %q", got)
				}
				assertMissing(t, filepath.Join(dir, "a.lua.off"))
				assertMissing(t, filepath.Join(dir, "n.lua"))
			})
		}
	}
}

func TestEnableFindsARenamedEditOfAnUnfinishedPack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua, rel := filepath.Join(cfg, "hypr", "user.d", "a.lua"), "wm/hypr/user.d/a.lua"
	packVersion(t, svc, map[string]string{rel: "one"}, deploy.PackOptions{})
	mustWriteFile(t, lua, "MY EDIT")
	svc.BeforeStage(failAt("clear"))
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{rel: "two"})}); !errors.Is(err, errKilled) {
		t.Fatalf("the run was not cut short: %v", err)
	}
	svc.BeforeStage(nil)
	if err := os.Rename(lua, lua+".off"); err != nil {
		t.Fatal(err)
	}
	if rep := switchPack(t, svc, "p", true); rep.Unchanged {
		t.Error("called enabled already while the file is off")
	}
	if got := readStr(t, lua); got != "MY EDIT" {
		t.Errorf("a.lua = %q", got)
	}
}

func TestYoungTemporaryFilesAreLeftAlone(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	rel := map[string]string{"wm/hypr/user.d/a.lua": "one"}
	packVersion(t, svc, rel, deploy.PackOptions{})
	young := filepath.Join(cfg, "hypr", "user.d", ".a.lua.kaiki-tmp-0123456789abcdef")
	mustWriteFile(t, young, "")
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "two"}, deploy.PackOptions{})
	if _, err := os.Stat(young); err != nil {
		t.Errorf("an apply deleted what another run may be writing: %v", err)
	}
	removePack(t, svc, "p")
	if _, err := os.Stat(young); err != nil {
		t.Errorf("a removal deleted what another run may be writing: %v", err)
	}
}

// The user saves a file after the run has looked at it and before the run comes
// to it.
func TestAnEditDuringARunSurvives(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/a.lua"
	editAt := func(svc *deploy.Service, stage, path string) {
		svc.BeforeStage(func(at string) error {
			if at == stage {
				mustWriteFile(t, path, "MY EDIT")
			}
			return nil
		})
	}
	for _, how := range []string{"remove", "drop", "take over"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			lua := filepath.Join(cfg, "hypr", "user.d", "a.lua")
			packVersion(t, svc, map[string]string{rel: "one", "wm/ui.json": "{}"}, deploy.PackOptions{})
			switch how {
			case "remove":
				editAt(svc, "files", lua)
				_, _ = svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "p"})
			case "drop":
				editAt(svc, "dropped", lua)
				_, _ = svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/ui.json": "{}"})})
			default:
				switchPack(t, svc, "p", false)
				editAt(svc, "clear", lua+".off")
				_, _ = svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "q", map[string]string{rel: "q"}), TakeOver: true})
			}
			svc.BeforeStage(nil)
			if !holds(t, filepath.Dir(cfg), "MY EDIT") {
				t.Error("the edit is nowhere outside the snapshots")
			}
		})
	}
}

func TestRollbackKeepsAnOhMyBashWithFilesOfTheUser(t *testing.T) {
	t.Parallel()
	svc, home := uninstallHome(t, "!! custom/themes/mine/\n")
	mustApply(t, svc, deploy.ApplyOptions{Shells: []deploy.Shell{deploy.Bash}})
	if rep := rollback(t, svc, ""); rep.OMBRemoved {
		t.Error("oh-my-bash is reported as removed")
	}
	if _, err := os.Stat(filepath.Join(home, ".oh-my-bash")); err != nil {
		t.Errorf("the user's files in it are gone: %v", err)
	}
}

// An apply that was cut short may have left the switched off file of the pack it
// takes from, which no receipt names as a file of its own any more.
func TestRollbackAllFindsTheFileOfAnUnfinishedTakeOver(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/s.lua"
	for _, edit := range []string{"", "MY EDIT"} {
		for _, stage := range []string{"dropped", "clear"} {
			t.Run(stage+" "+edit, func(t *testing.T) {
				t.Parallel()
				svc, cfg := packV2Home(t)
				lua := filepath.Join(cfg, "hypr", "user.d", "s.lua")
				applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{rel: "a"})})
				if err := os.Rename(lua, lua+".off"); err != nil {
					t.Fatal(err)
				}
				applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{rel: "a2"})})
				switchPack(t, svc, "a", false)
				if edit != "" {
					mustWriteFile(t, lua+".off", edit)
				}
				svc.BeforeStage(failAt(stage))
				if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{rel: "b"}), TakeOver: true}); !errors.Is(err, errKilled) {
					t.Fatalf("the run was not cut short: %v", err)
				}
				svc.BeforeStage(nil)
				rollbackAll(t, svc, false)
				assertMissing(t, lua)
				if edit != "" {
					if got := readStr(t, lua+".off"); got != edit {
						t.Errorf("s.lua.off = %q", got)
					}
					return
				}
				assertMissing(t, lua+".off")
			})
		}
	}
}

// The record that an unfinished take-over leaves behind expects the other pack's
// file. That does not make it this pack's own when it takes the file once more.
func TestTakingBackAfterAnUnfinishedTakeOverKeepsACopy(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/s.lua"
	svc, cfg := packV2Home(t)
	one := deploy.PackOptions{Path: v2Pack(t, "one", map[string]string{rel: "one"}), TakeOver: true}
	two := deploy.PackOptions{Path: v2Pack(t, "two", map[string]string{rel: "two"}), TakeOver: true}
	applyPack(t, svc, two)
	svc.BeforeStage(failAt("close"))
	if _, err := svc.ApplyPack(t.Context(), one); !errors.Is(err, errKilled) {
		t.Fatalf("the run was not cut short: %v", err)
	}
	svc.BeforeStage(nil)
	applyPack(t, svc, two)
	applyPack(t, svc, one)
	removePack(t, svc, "one")
	if got := readStr(t, filepath.Join(cfg, "hypr", "user.d", "s.lua")); got != "two" {
		t.Errorf("s.lua = %q", got)
	}
}

// Pack b took s.lua over from the disabled a and was cut short after writing it.
// Then somebody switched b's file off by hand.
func TestRollbackAllFindsARenamedFileOfAnUnfinishedTakeOver(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/s.lua"
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "s.lua")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{rel: "a"})})
	switchPack(t, svc, "a", false)
	svc.BeforeStage(failAt("close"))
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{rel: "b"}), TakeOver: true}); !errors.Is(err, errKilled) {
		t.Fatalf("the run was not cut short: %v", err)
	}
	svc.BeforeStage(nil)
	if err := os.Rename(lua, lua+".off"); err != nil {
		t.Fatal(err)
	}
	rollbackAll(t, svc, false)
	assertMissing(t, lua)
	assertMissing(t, lua+".off")
}

func TestUndoingAnUnfinishedRemovalSwitchesThePluginOnAgain(t *testing.T) {
	t.Parallel()
	ps := map[string]string{"plugins/ps/plugin.json": psPlugin}
	for _, stage := range removeStages()[2:] {
		t.Run(stage, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", ps)})
			switchPack(t, svc, "a", false)
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "b", ps), TakeOver: true})
			svc.BeforeStage(failAt(stage))
			if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "b"}); !errors.Is(err, errKilled) {
				t.Fatalf("the removal was not cut short: %v", err)
			}
			svc.BeforeStage(nil)
			rollback(t, svc, "")
			if !barHas(t, cfg, "ps") {
				t.Error("the plugin of the enabled pack does not run")
			}
		})
	}
}

// The file of the pack that took over, switched off by hand, stands where the
// other pack's file was. It is no edit of that one.
func TestRollbackOfATakeOverAfterAHandRename(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/s.lua"
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "s.lua")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{rel: "a"})})
	switchPack(t, svc, "a", false)
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{rel: "b"}), TakeOver: true})
	if err := os.Rename(lua, lua+".off"); err != nil {
		t.Fatal(err)
	}
	rollback(t, svc, "")
	assertMissing(t, lua)
	if got := readStr(t, lua+".off"); got != "a" {
		t.Errorf("s.lua.off = %q", got)
	}
}

func TestRollbackOfAHandBackAfterAHandRename(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/s.lua"
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "s.lua")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{rel: "a"})})
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{rel: "b"}), TakeOver: true})
	switchPack(t, svc, "b", false)
	removePack(t, svc, "b")
	if err := os.Rename(lua, lua+".off"); err != nil {
		t.Fatal(err)
	}
	rollback(t, svc, "")
	assertMissing(t, lua)
	if got := readStr(t, lua+".off"); got != "b" {
		t.Errorf("s.lua.off = %q", got)
	}
}

// After a rollback, an unfinished pack can name a file that the pack it was taken
// from has too. An edit there is of that pack's file, and is not to be moved.
func TestEnableLeavesAFileTheOtherPackStillHas(t *testing.T) {
	t.Parallel()
	const rel = "wm/hypr/user.d/s.lua"
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "s.lua")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "a", map[string]string{rel: "a"})})
	switchPack(t, svc, "a", false)
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{rel: "b", "wm/hypr/user.d/t.lua": "t"}), TakeOver: true})
	switchPack(t, svc, "b", false)
	next := deploy.PackOptions{Path: v2Pack(t, "b", map[string]string{"wm/hypr/user.d/t.lua": "t 2"})}
	svc.BeforeStage(failAt("close"))
	if _, err := svc.ApplyPack(t.Context(), next); !errors.Is(err, errKilled) {
		t.Fatalf("the apply was not cut short: %v", err)
	}
	svc.BeforeStage(nil)
	applyPack(t, svc, next)
	if err := os.WriteFile(lua+".off", []byte("edit"), 0o600); err != nil {
		t.Fatal(err)
	}
	rollback(t, svc, "")
	for _, p := range packs(t, svc) {
		t.Logf("%s: %s, enabled %v, %d files", p.Name, p.Status, p.Enabled, p.Files)
	}
	switchPack(t, svc, "b", true)
	assertMissing(t, lua)
	if got := readStr(t, lua+".off"); got != "edit" {
		t.Errorf("s.lua.off = %q", got)
	}
}
