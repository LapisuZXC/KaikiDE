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

func namedPack(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	pack := v2Pack(t, name, files)
	mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "`+name+`"}`)
	return pack
}

// savedEdit is where a removal moves the edited user.d file or plugin rel.
func savedEdit(cfg, pack, rel string) string {
	return filepath.Join(filepath.Dir(cfg), ".local", "state", "kaiki", "packs", pack, "saved", rel)
}

// Undoing a removal puts an edit back and drops the copy. When a new file stands
// in its place the edit cannot go back, and the copy is the only one there is.
func TestRollbackKeepsASavedEditItCannotPutBack(t *testing.T) {
	t.Parallel()
	pack := map[string]string{
		"wm/hypr/user.d/qa.lua":   "-- qa\n",
		"plugins/ocr/plugin.json": `{"api": 1, "name": "OCR", "bar": [{"id": "go", "icon": "x", "run": ["true"]}]}`,
	}
	for rel, saved := range map[string]string{
		"hypr/user.d/qa.lua":            "user.d/qa.lua",
		"kaiki/plugins/ocr/plugin.json": "plugins/ocr/plugin.json",
	} {
		for _, stage := range removeStages() {
			t.Run(rel+" "+stage, func(t *testing.T) {
				t.Parallel()
				svc, cfg := packV2Home(t)
				file, edit := filepath.Join(cfg, filepath.FromSlash(rel)), `{"api": 1, "name": "MY-EDIT"}`
				applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, "qa", pack)})
				mustWriteFile(t, file, edit)
				svc.BeforeStage(failAt(stage))
				if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "qa"}); (err != nil) != (stage != "") {
					t.Fatal(err)
				}
				svc.BeforeStage(nil)
				if _, err := os.Stat(savedEdit(cfg, "qa", saved)); err != nil {
					return // cut short before anything was moved
				}
				mustWriteFile(t, file, `{"api": 1, "name": "new"}`)
				rep := rollback(t, svc, "")
				if got := readStr(t, file); !strings.Contains(got, "new") {
					t.Errorf("the new file became %q", got)
				}
				if got := readStr(t, savedEdit(cfg, "qa", saved)); got != edit {
					t.Errorf("the saved edit = %q", got)
				}
				if !slices.ContainsFunc(rep.Actions, func(a deploy.ActionResult) bool {
					return a.Status == "skipped" && a.Path == savedEdit(cfg, "qa", saved)
				}) {
					t.Errorf("the report does not name the copy: %+v", rep.Actions)
				}
				rollbackAll(t, svc, false)
				if got := readStr(t, savedEdit(cfg, "qa", saved)); got != edit {
					t.Errorf("after rollback --all the saved edit = %q", got)
				}
			})
		}
	}
}

// Undoing everything after a removal must not put the edited file back where
// Hyprland loads it: the pack is gone, and the copy is safe.
func TestRollbackAllLeavesASavedEditAside(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	file := filepath.Join(cfg, "hypr", "user.d", "qa.lua")
	applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, "qa", map[string]string{"wm/hypr/user.d/qa.lua": "-- qa\n"})})
	mustWriteFile(t, file, "-- MY-EDIT\n")
	removePack(t, svc, "qa")
	rollbackAll(t, svc, false)
	assertMissing(t, file)
	if got := readStr(t, savedEdit(cfg, "qa", "user.d/qa.lua")); got != "-- MY-EDIT\n" {
		t.Errorf("saved = %q", got)
	}
}

// The user edits a file of one pack, another takes the file over, and both go.
// Nothing of a removed pack may stay where it is loaded, an edit of it included.
func TestAnEditOfATakenOverFileIsSavedWhenBothPacksGo(t *testing.T) {
	t.Parallel()
	for name, order := range map[string][]string{"the edited one first": {"a", "b"}, "the taker first": {"b", "a"}, "taken back": {"take back", "a", "b"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			home, file := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d", "x.lua")
			mustWriteFile(t, filepath.Join(cfg, "hypr", "user.lua"), "mine")
			// The backup of the edit keeps the directory either way.
			mustWriteFile(t, filepath.Join(cfg, "hypr", "user.d", "mine.lua"), "mine")
			before := userTree(t, home)
			packA := namedPack(t, "a", map[string]string{"wm/hypr/user.d/x.lua": "a", "wm/hypr/user.lua": "a"})
			applyPack(t, svc, deploy.PackOptions{Path: packA})
			mustWriteFile(t, file, "MY-EDIT")
			applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, "b", map[string]string{"wm/hypr/user.d/x.lua": "b"}), TakeOver: true})
			for _, step := range order {
				if step == "take back" {
					applyPack(t, svc, deploy.PackOptions{Path: packA, TakeOver: true})
					continue
				}
				beforeStep := userTree(t, home)
				removePack(t, svc, step)
				rollback(t, svc, "")
				assertTree(t, "removal of "+step+" undone", userTree(t, home), beforeStep)
				removePack(t, svc, step)
			}
			assertTree(t, "both gone", userTree(t, home), before)
			if got := readStr(t, savedEdit(cfg, "a", "user.d/x.lua")); got != "MY-EDIT" {
				t.Errorf("saved = %q", got)
			}
		})
	}
}

// One path that cannot be read stays, as the plan says, and does not keep the
// rest of the pack.
func TestRemoveGoesOnPastAnUnreadablePath(t *testing.T) {
	t.Parallel()
	replace := func(with func(t *testing.T, path string)) func(*testing.T, string) {
		return func(t *testing.T, path string) {
			t.Helper()
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			with(t, path)
		}
	}
	mkdir := func(t *testing.T, path string) {
		t.Helper()
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, spoil := range map[string]func(t *testing.T, path string){
		"a directory": replace(mkdir),
		"no permission": func(t *testing.T, path string) {
			t.Helper()
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
		},
		"a link to a directory": replace(func(t *testing.T, path string) {
			t.Helper()
			if err := os.Symlink(t.TempDir(), path); err != nil {
				t.Fatal(err)
			}
		}),
		"a parent that is a file": func(t *testing.T, path string) {
			t.Helper()
			if err := os.RemoveAll(filepath.Dir(path)); err != nil {
				t.Fatal(err)
			}
			mustWriteFile(t, filepath.Dir(path), "a file\n")
		},
	} {
		for _, rel := range []string{"hypr/user.d/qa.lua", "foo/conf", "kaiki/plugins/ocr/plugin.json", "waybar/style.css"} {
			t.Run(name+" "+rel, func(t *testing.T) {
				t.Parallel()
				svc, cfg := packV2Home(t)
				path, anim := filepath.Join(cfg, filepath.FromSlash(rel)), filepath.Join(cfg, "kaiki", "anim.json")
				applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, "qa", map[string]string{
					"wm/hypr/user.d/qa.lua": "-- qa\n", "wm/anim.json": "{}", "config/foo/conf": "x", "wm/waybar/style.css": "y",
					"plugins/ocr/plugin.json": `{"api": 1, "name": "OCR", "bar": [{"id": "go", "icon": "x", "run": ["true"]}]}`,
				})})
				spoil(t, path)
				spoiled, err := os.Lstat(path)
				plan, planErr := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "qa", DryRun: true})
				if planErr != nil {
					t.Fatal(planErr)
				}
				rep := removePack(t, svc, "qa")
				if len(rep.Actions) != len(plan.Actions) || !slices.ContainsFunc(rep.Kept, func(k deploy.KeptFile) bool { return k.Path == path }) {
					t.Errorf("plan %+v, report %+v", plan, rep)
				}
				assertMissing(t, anim)
				assertNoReceipt(t, cfg, "qa")
				back := rollback(t, svc, "")
				if !slices.ContainsFunc(back.Actions, func(a deploy.ActionResult) bool { return a.Path == path && a.Status == "skipped" }) {
					t.Errorf("rollback = %+v", back.Actions)
				}
				now, nowErr := os.Lstat(path)
				if (err == nil) != (nowErr == nil) || (err == nil && now.Mode() != spoiled.Mode()) {
					t.Errorf("the path was %v (%v), is %v (%v)", spoiled, err, now, nowErr)
				}
				if readStr(t, anim) != "{}" {
					t.Error("the rollback did not bring the rest back")
				}
				removePack(t, svc, "qa")
				rollbackAll(t, svc, false)
				if _, last := os.Lstat(path); (last == nil) != (err == nil) {
					t.Errorf("after rollback --all: %v", last)
				}
			})
		}
	}
}

// An unreadable package list is the user's trouble, not a reason to keep a pack.
func TestRemoveGoesOnPastAnUnreadablePackageList(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	list := filepath.Join(cfg, "kaiki", "pkg_user.lst")
	applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, "qa", map[string]string{"wm/hypr/user.d/qa.lua": "-- qa\n", "packages/pkg_user.lst": "fd\n"})})
	if err := os.Chmod(list, 0); err != nil {
		t.Fatal(err)
	}
	rep := removePack(t, svc, "qa")
	if !slices.ContainsFunc(rep.Kept, func(k deploy.KeptFile) bool { return k.Path == list }) {
		t.Errorf("report = %+v", rep)
	}
	assertMissing(t, filepath.Join(cfg, "hypr", "user.d", "qa.lua"))
}

// The advice must never lead to undoing some other run.
func TestAFailedRemovalSaysWhatToDo(t *testing.T) {
	t.Parallel()
	for _, stage := range removeStages()[1:] {
		svc, _ := packV2Home(t)
		applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, "qa", map[string]string{"wm/hypr/user.d/qa.lua": "-- qa\n"})})
		svc.BeforeStage(failAt(stage))
		rep, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "qa"})
		if !errors.Is(err, errKilled) {
			t.Fatalf("%s: %v", stage, err)
		}
		want := "kaiki deploy rollback --snapshot=" + rep.SnapshotID
		if stage == "snapshot" || stage == "open" {
			want = "nothing was changed"
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", stage, err, want)
		}
	}
}

// A linked package list stays a link, and one that goes is called removed.
func TestRemoveOfAnEmptiedPackageList(t *testing.T) {
	t.Parallel()
	for _, linked := range []bool{false, true} {
		svc, cfg := packV2Home(t)
		list, target := filepath.Join(cfg, "kaiki", "pkg_user.lst"), filepath.Join(t.TempDir(), "list")
		if linked {
			mustWriteFile(t, target, "")
			mustWriteFile(t, filepath.Join(cfg, "kaiki", "x"), "")
			if err := os.Symlink(target, list); err != nil {
				t.Fatal(err)
			}
		}
		applyPack(t, svc, deploy.PackOptions{Path: namedPack(t, "qa", map[string]string{"packages/pkg_user.lst": "fd\n"})})
		plan, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "qa", DryRun: true})
		if err != nil {
			t.Fatal(err)
		}
		rep := removePack(t, svc, "qa")
		want := map[bool]string{false: "removed", true: "changed"}[linked]
		if len(rep.Actions) != 1 || rep.Actions[0].Status != want || plan.Actions[0].Status != map[bool]string{false: "would-remove", true: "would-change"}[linked] {
			t.Errorf("linked %v: plan %+v, actions %+v", linked, plan.Actions, rep.Actions)
		}
		info, err := os.Lstat(list)
		if linked && (err != nil || info.Mode()&os.ModeSymlink == 0 || readStr(t, target) != "") {
			t.Errorf("the link is gone or not emptied: %v %v", info, err)
		}
		if !linked && !os.IsNotExist(err) {
			t.Errorf("the list is still there: %v", err)
		}
		rollback(t, svc, "")
		if got := readStr(t, list); got != "fd\n" {
			t.Errorf("linked %v: undone = %q", linked, got)
		}
	}
}
