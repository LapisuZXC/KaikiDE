package deploy_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
)

var errKilled = errors.New("killed")

// removeStages are the points a removal can be cut short at; "" is none.
func removeStages() []string {
	return []string{"", "snapshot", "open", "files", "bar", "others", "record", "receipt", "copies"}
}

func failAt(stage string) func(string) error {
	return func(at string) error {
		if at == stage {
			return errKilled
		}
		return nil
	}
}

func removePack(t *testing.T, svc *deploy.Service, name string) deploy.RemoveReport {
	t.Helper()
	rep, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: name})
	if err != nil {
		t.Fatalf("RemovePack(%q): %v", name, err)
	}
	return rep
}

// userTree is everything under home, directories included, that is not
// KaikiDE's own state, its snapshots, its generated files or a backup it made.
func userTree(t *testing.T, home string) map[string]string {
	t.Helper()
	tree := make(map[string]string)
	own := []string{".local/state/kaiki", ".local/share/kaiki/deploy", ".config/kaiki/generated"}
	parents := []string{".", ".config", ".local", ".local/state", ".local/share", ".local/share/kaiki", ".config/kaiki"}
	err := filepath.WalkDir(home, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(home, path)
		if slices.Contains(own, rel) {
			return filepath.SkipDir
		}
		if slices.Contains(parents, rel) || strings.Contains(rel, writeguard.BackupSuffix) {
			return nil
		}
		if d.IsDir() {
			tree[rel+"/"] = ""
			return nil
		}
		tree[rel] = readStr(t, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func assertTree(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for rel, body := range want {
		if now, ok := got[rel]; !ok || now != body {
			t.Errorf("%s: %s = %q (there: %v), want %q", what, rel, now, ok, body)
		}
	}
	for rel, body := range got {
		if _, ok := want[rel]; !ok {
			t.Errorf("%s: %s is left with %q", what, rel, body)
		}
	}
}

func jpLike(t *testing.T) string {
	t.Helper()
	return v2Pack(t, "jp", map[string]string{
		"wm/hypr/user.d/jp.lua":        "-- jp\n",
		"wm/hypr/user.lua":             "-- from jp\n",
		"config/fcitx5/profile":        "profile\n",
		"config/fcitx5/conf/a.conf":    "a\n",
		"plugins/ocr/plugin.json":      `{"api": 1, "name": "OCR", "bar": [{"id": "go", "icon": "x", "run": ["true"]}]}`,
		"packages/pkg_user.lst":        "# Fonts\nnoto-fonts-cjk\n# Reader\nfoliate\nripgrep\n",
		"packages/pkg_aur.lst":         "mcomix\n",
		"themes/fonts/jp/jp.ttf":       "font",
		"themes/wallpapers/kage/a.png": "png",
	})
}

func TestRemoveGivesTheOriginalTreeBack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	mustWriteFile(t, filepath.Join(cfg, "hypr", "user.lua"), "-- mine\n")
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "pkg_user.lst"), "# mine\n\nripgrep\n\nhtop\n")
	before := userTree(t, home)
	applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
	applied := userTree(t, home)

	plan, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "jp", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	assertTree(t, "a dry run", userTree(t, home), applied)
	mustReceipt(t, cfg, "jp")

	rep := removePack(t, svc, "jp")
	assertTree(t, "after the removal", userTree(t, home), before)
	assertNoReceipt(t, cfg, "jp")
	if len(plan.Actions) != len(rep.Actions) {
		t.Errorf("the plan has %d actions, the run %d", len(plan.Actions), len(rep.Actions))
	}
	// KaikiDE needs noto-fonts-cjk itself, and the user had ripgrep.
	if !slices.Equal(rep.Packages, []string{"foliate"}) || !slices.Equal(rep.AURPackages, []string{"mcomix"}) {
		t.Errorf("candidates = %q and %q", rep.Packages, rep.AURPackages)
	}
	if !rep.Session || len(rep.Kept)+len(rep.KeptDirs)+len(rep.Saved) != 0 {
		t.Errorf("report = %+v", rep)
	}

	rollback(t, svc, "")
	assertTree(t, "after undoing the removal", userTree(t, home), applied)
	r := mustReceipt(t, cfg, "jp")
	if got := priorOf(t, cfg, r, filepath.Join(cfg, "hypr", "user.lua")); r.Status != "installed" || got != "-- mine\n" {
		t.Errorf("receipt = %s, prior %q", r.Status, got)
	}
	removePack(t, svc, "jp")
	assertTree(t, "after removing it again", userTree(t, home), before)
}

func TestRemoveOfAnUnknownPackNamesTheInstalled(t *testing.T) {
	t.Parallel()
	svc, _ := packV2Home(t)
	applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
	for _, name := range []string{"nope", "../jp", ""} {
		_, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: name})
		if !errors.Is(err, deploy.ErrPackNotInstalled) || !strings.Contains(err.Error(), "installed: jp") {
			t.Errorf("RemovePack(%q) = %v", name, err)
		}
	}
}

func TestRemoveKeepsEdits(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	user := filepath.Join(cfg, "hypr", "user.lua")
	lua := filepath.Join(cfg, "hypr", "user.d", "jp.lua")
	manifest := filepath.Join(cfg, "kaiki", "plugins", "ocr", "plugin.json")
	saved := filepath.Join(home, ".local", "state", "kaiki", "packs", "jp", "saved")
	mustWriteFile(t, user, "-- mine\n")
	edited := strings.ReplaceAll(`{"api": 1, "name": "OCR"}`, "OCR", "Mine")
	for round := range 2 {
		applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
		mustWriteFile(t, user, fmt.Sprintf("-- edited %d\n", round))
		mustWriteFile(t, lua, fmt.Sprintf("-- edit %d\n", round))
		mustWriteFile(t, manifest, edited)
		if err := os.Remove(filepath.Join(cfg, "fcitx5", "profile")); err != nil {
			t.Fatal(err)
		}
		before := userTree(t, home)
		rep := removePack(t, svc, "jp")
		assertMissing(t, lua)
		assertMissing(t, manifest)
		assertMissing(t, filepath.Join(cfg, "fcitx5"))
		if len(rep.Kept) != 1 || rep.Kept[0].Path != user || readStr(t, rep.Kept[0].Prior) == "" || readStr(t, user) != fmt.Sprintf("-- edited %d\n", round) {
			t.Errorf("kept = %+v", rep.Kept)
		}
		if len(rep.Saved) != 2 {
			t.Errorf("saved = %+v", rep.Saved)
		}
		rollback(t, svc, "")
		assertTree(t, "after undoing the removal", userTree(t, home), before)
		removePack(t, svc, "jp")
	}
	// The second edit did not replace the first.
	if a, b := readStr(t, filepath.Join(saved, "user.d", "jp.lua")), readStr(t, filepath.Join(saved, "user.d", "jp.lua.1")); a != "-- edit 0\n" || b != "-- edit 1\n" {
		t.Errorf("saved = %q and %q", a, b)
	}
	// Uninstalling does not take the saved edits.
	rollbackAll(t, svc, false)
	if got := readStr(t, filepath.Join(saved, "user.d", "jp.lua")); got != "-- edit 0\n" {
		t.Errorf("saved after rollback --all = %q", got)
	}
}

func TestRemoveTreatsAConfigDirectoryAsAWhole(t *testing.T) {
	t.Parallel()
	pack := map[string]string{"config/nvim/init.lua": "init\n", "config/nvim/lua/a.lua": "a\n", "config/nvim/lua/b.lua": "b\n"}
	for name, tc := range map[string]struct {
		mine   map[string]string // before the pack
		change map[string]string // after it
		keeps  string
	}{
		"untouched":                          {},
		"an edited file":                     {change: map[string]string{"lua/a.lua": "mine\n"}, keeps: "lua/a.lua: changed"},
		"a file of the user's":               {change: map[string]string{"lua/mine.lua": "mine\n"}, keeps: "lua/mine.lua"},
		"replaced":                           {mine: map[string]string{"init.lua": "old\n", "lua/old.lua": "old\n"}},
		"replaced, then a new file":          {mine: map[string]string{"init.lua": "old\n", "lua/old.lua": "old\n"}, change: map[string]string{"new.lua": "x"}, keeps: "new.lua"},
		"replaced, then the user's own edit": {mine: map[string]string{"init.lua": "old\n", "lua/old.lua": "old\n"}, change: map[string]string{"lua/old.lua": "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			nvim := filepath.Join(cfg, "nvim")
			for rel, body := range tc.mine {
				mustWriteFile(t, filepath.Join(nvim, rel), body)
			}
			before := userTree(t, filepath.Dir(cfg))
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "nvim", pack), ReplaceConfig: []string{"nvim"}})
			for rel, body := range tc.change {
				mustWriteFile(t, filepath.Join(nvim, rel), body)
				if _, there := before[".config/nvim/"+rel]; there {
					before[".config/nvim/"+rel] = body
				}
			}
			changed := userTree(t, filepath.Dir(cfg))
			rep := removePack(t, svc, "nvim")
			if tc.keeps == "" {
				assertTree(t, "removed", userTree(t, filepath.Dir(cfg)), before)
				if len(rep.KeptDirs)+len(rep.Kept) != 0 {
					t.Errorf("report = %+v", rep)
				}
				return
			}
			assertTree(t, "kept", userTree(t, filepath.Dir(cfg)), changed)
			if len(rep.KeptDirs) != 1 || rep.KeptDirs[0].Path != nvim || !strings.Contains(rep.KeptDirs[0].Reason, tc.keeps) {
				t.Errorf("kept dirs = %+v", rep.KeptDirs)
			}
			for _, kept := range rep.Kept {
				if kept.Path == filepath.Join(nvim, "init.lua") && readStr(t, kept.Prior) != "old\n" {
					t.Errorf("the user's init.lua is not where the report says: %+v", kept)
				}
			}
			if _, replaced := tc.mine["init.lua"]; replaced && len(rep.Kept) == 0 {
				t.Error("the report does not say where the user's own init.lua is")
			}
		})
	}
}

// Taken over, a file goes back to the pack that had it, or past it when that
// pack is gone already.
func TestRemoveAfterATakeOver(t *testing.T) {
	t.Parallel()
	for _, order := range [][]string{{"one", "two", "three"}, {"one", "three", "two"}, {"two", "one", "three"}, {"two", "three", "one"}, {"three", "one", "two"}, {"three", "two", "one"}} {
		svc, cfg := packV2Home(t)
		home, user := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.lua")
		mustWriteFile(t, user, "mine")
		before := userTree(t, home)
		names := []string{"one", "two", "three"}
		for _, name := range names {
			applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, name, map[string]string{"wm/hypr/user.lua": name, "wm/anim.json": name, "wm/hypr/user.d/" + name + ".lua": name}), TakeOver: true})
		}
		left := slices.Clone(names)
		for _, name := range order {
			removePack(t, svc, name)
			left = slices.DeleteFunc(left, func(n string) bool { return n == name })
			want := "mine"
			if len(left) > 0 {
				want = left[len(left)-1]
			}
			if got := readStr(t, user); got != want {
				t.Errorf("%v: after removing %s user.lua is %q, want %q", order, name, got, want)
			}
		}
		assertTree(t, fmt.Sprint(order), userTree(t, home), before)
	}
}

func TestRemoveLeavesPackageNamesAnotherPackBrings(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	list := filepath.Join(cfg, "kaiki", "pkg_user.lst")
	mustWriteFile(t, list, "htop\n\n# end")
	for name, body := range map[string]string{"one": "fd\ntesseract\n"} {
		applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, name, map[string]string{"packages/pkg_user.lst": body})})
	}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "two", map[string]string{"packages/pkg_user.lst": "tesseract\nfoliate\nhtop\n"})})
	rep := removePack(t, svc, "one")
	if got := readStr(t, list); got != "htop\n\n# end\ntesseract\nfoliate\n" || !slices.Equal(rep.Packages, []string{"fd"}) {
		t.Errorf("list = %q, candidates %q", got, rep.Packages)
	}
	rep = removePack(t, svc, "two")
	if got := readStr(t, list); got != "htop\n\n# end\n" || !slices.Equal(rep.Packages, []string{"tesseract", "foliate"}) {
		t.Errorf("list = %q, candidates %q", got, rep.Packages)
	}
	if !strings.Contains(strings.Join(rep.Notes, "\n"), "had them there: htop") {
		t.Errorf("notes = %q", rep.Notes)
	}
	// Uninstalling after that must not take the user's own list.
	rollbackAll(t, svc, false)
	if got := readStr(t, list); !strings.HasPrefix(got, "htop\n\n# end") {
		t.Errorf("list after rollback --all = %q", got)
	}
}

func TestRemoveWithAReceiptWithoutPackageNames(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	list := filepath.Join(cfg, "kaiki", "pkg_user.lst")
	mustWriteFile(t, list, "htop\n")
	pack := v2Pack(t, "p", map[string]string{"packages/pkg_user.lst": "fd\nhtop\n", "wm/anim.json": "{}\n"})
	forget := func() {
		r := mustReceipt(t, cfg, "p")
		r.Lists, r.ListsRecorded = nil, false
		if err := packReceipts(cfg).Save(r); err != nil {
			t.Fatal(err)
		}
	}
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	forget()
	rep := removePack(t, svc, "p")
	if got := readStr(t, list); got != "htop\nfd\n" || len(rep.Packages) != 0 || !strings.Contains(strings.Join(rep.Notes, "\n"), "before kaiki recorded package names") {
		t.Errorf("list = %q, report %+v", got, rep)
	}
	rollback(t, svc, "")

	// Applied again, the snapshots tell which names the pack brought.
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	rep = removePack(t, svc, "p")
	if got := readStr(t, list); got != "htop\n" || !slices.Equal(rep.Packages, []string{"fd"}) {
		t.Errorf("after applying again: list = %q, report %+v", got, rep)
	}
}

// A pack with "strategy": "replace" had put its list in place of the user's.
func TestRemoveBringsReplacedPackageNamesBack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	list := filepath.Join(cfg, "kaiki", "pkg_user.lst")
	mustWriteFile(t, list, "htop\nfd\n")
	pack := v2Pack(t, "p", map[string]string{"packages/pkg_user.lst": "foliate\n"})
	mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "p", "modules": {"packages": {"strategy": "replace"}}}`)
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	removePack(t, svc, "p")
	if got := readStr(t, list); got != "htop\nfd\n" {
		t.Errorf("list = %q", got)
	}
}

func TestRemoveCutShortIsFinishedByTheNext(t *testing.T) {
	t.Parallel()
	for _, stage := range removeStages()[1:] {
		svc, cfg := packV2Home(t)
		home := filepath.Dir(cfg)
		lua := filepath.Join(cfg, "hypr", "user.d", "jp.lua")
		mustWriteFile(t, filepath.Join(cfg, "hypr", "user.lua"), "-- mine\n")
		before := userTree(t, home)
		applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
		mustWriteFile(t, lua, "-- edited\n")
		applied := userTree(t, home)

		svc.BeforeStage(failAt(stage))
		if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "jp"}); !errors.Is(err, errKilled) {
			t.Fatalf("%s: err = %v", stage, err)
		}
		svc.BeforeStage(nil)
		if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "jp"}); err != nil && !errors.Is(err, deploy.ErrPackNotInstalled) {
			t.Fatalf("%s: %v", stage, err)
		}
		assertTree(t, stage, userTree(t, home), before)
		assertNoReceipt(t, cfg, "jp")
		if got := readStr(t, filepath.Join(home, ".local", "state", "kaiki", "packs", "jp", "saved", "user.d", "jp.lua")); got != "-- edited\n" {
			t.Errorf("%s: saved = %q", stage, got)
		}
		// One rollback undoes both runs.
		rollback(t, svc, "")
		assertTree(t, stage+", undone", userTree(t, home), applied)
		if r := mustReceipt(t, cfg, "jp"); r.Status != "installed" || r.Removing != "" {
			t.Errorf("%s: receipt = %+v", stage, r)
		}
	}
}

func TestRemoveOfAPendingPack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	user := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, user, "-- mine\n")
	// The plugin is written after user.lua; its directory is in the way.
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "plugins"), "a file")
	before := userTree(t, home)
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: jpLike(t)}); err == nil {
		t.Skip("the apply is refused before it writes")
	}
	if len(packs(t, svc)) == 0 {
		return // refused before the first file: nothing to remove
	}
	removePack(t, svc, "jp")
	assertTree(t, "pending", userTree(t, home), before)
}

func packs(t *testing.T, svc *deploy.Service) []deploy.InstalledPack {
	t.Helper()
	list, err := svc.InstalledPacks()
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestRemoveStopsAtAReadOnlyDirectory(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root writes anywhere")
	}
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	before := userTree(t, home)
	applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
	dir := filepath.Join(cfg, "hypr", "user.d")
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // G302: a directory needs x
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // G302: a directory needs x
	_, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "jp"})
	if err == nil || !strings.Contains(err.Error(), "kaiki pack remove jp again") {
		t.Fatalf("err = %v", err)
	}
	if list := packs(t, svc); len(list) != 1 || list[0].Status != "removing" {
		t.Errorf("list = %+v", list)
	}
	if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // G302: a directory needs x
		t.Fatal(err)
	}
	if rep := removePack(t, svc, "jp"); !rep.Resumed {
		t.Errorf("report = %+v", rep)
	}
	assertTree(t, "after the second run", userTree(t, home), before)
}

func TestRollbackOfAnOlderRunAfterARemoval(t *testing.T) {
	t.Parallel()
	svc, _ := packV2Home(t)
	applied := applyPack(t, svc, deploy.PackOptions{Path: jpLike(t)})
	removed := removePack(t, svc, "jp")
	_, err := svc.Rollback(t.Context(), deploy.RollbackOptions{SnapshotID: applied.SnapshotID})
	if !errors.Is(err, deploy.ErrLaterRun) || !strings.Contains(err.Error(), removed.SnapshotID) {
		t.Errorf("err = %v, want ErrLaterRun naming %s", err, removed.SnapshotID)
	}
}

// A theme switch rewrites anim.json; that is no edit, and the user's own
// version comes back.
func TestRemoveAfterAThemeSwitch(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	anim := filepath.Join(cfg, "kaiki", "anim.json")
	mustWriteFile(t, anim, "mine")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/anim.json": "fast"})})
	guard := writeguard.New(filepath.Join(filepath.Dir(cfg), ".local", "state", "kaiki", "written.json"), nil)
	if err := guard.Carry(anim, func() error { return os.WriteFile(anim, []byte("switched"), 0o600) }); err != nil {
		t.Fatal(err)
	}
	removePack(t, svc, "p")
	if got := readStr(t, anim); got != "mine" {
		t.Errorf("anim.json = %q", got)
	}
}

func (r *orderRun) editUserD() {
	name := []string{"a.lua", "b.lua", "shared.lua", "shared.lua"}[r.rng.IntN(4)]
	path := filepath.Join(r.cfg, "hypr", "user.d", name)
	if _, err := os.Stat(path); err == nil {
		r.write(path)
		r.log += ", edit " + name
	}
}

// Any packs, applied over each other in any order from any folder and removed
// in any order, some of them in two goes, leave what was there before the first.
// Files of theirs in user.d that the user edited are loaded no more, whichever
// pack had them last, and are kept elsewhere.
func TestRemovingEveryPackLeavesTheOriginalTree(t *testing.T) {
	t.Parallel()
	for seed := range uint64(40) {
		svc, home := uninstallHome(t, "")
		r := &orderRun{
			t: t, svc: svc, home: home, cfg: filepath.Join(home, ".config"), log: fmt.Sprintf("seed %d", seed), deploys: map[string]bool{}, onlyLua: true, ever: map[string]bool{}, renamed: map[string]bool{}, spoiled: map[string]bool{},
			rng: rand.New(rand.NewPCG(seed, 7)), //nolint:gosec // G404: a repeatable test sequence, not a secret
		}
		for _, rel := range []string{"hypr/user.lua", "kaiki/anim.json", "waybar/style.css", "kaiki/pkg_user.lst", "kaiki/desktop.json"} {
			if r.rng.IntN(2) == 0 {
				mustWriteFile(t, filepath.Join(r.cfg, rel), "mine\n")
			}
		}
		mustWriteFile(t, filepath.Join(r.cfg, "hypr", "user.d", "mine.lua"), "mine\n") // backups would keep the directory anyway
		before := userTree(t, home)
		steps := []func(){r.apply, r.apply, r.apply, r.remove, r.editUserD, r.editUserD}
		for range 10 {
			steps[r.rng.IntN(len(steps))]()
			r.assertNoEditLost()
		}
		all := r.allEdits()
		left := packs(t, svc)
		r.rng.Shuffle(len(left), func(i, j int) { left[i], left[j] = left[j], left[i] })
		for _, p := range left {
			removePack(t, svc, p.Name)
			r.log += ", remove " + p.Name
			r.assertNoEditLost()
		}
		assertTree(t, r.log, userTree(t, home), before)
		r.assertEditsSomewhere(all)
		if t.Failed() {
			return
		}
	}
}

// Until a removal that was cut short is finished, nobody can say whose its files
// are, so no pack may write them.
func TestApplyWaitsForACutShortRemoval(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	file := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, file, "-- mine\n")
	named := func(name, rel string) string {
		pack := v2Pack(t, name, map[string]string{rel: "-- " + name + "\n"})
		mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "`+name+`"}`)
		return pack
	}
	applyPack(t, svc, deploy.PackOptions{Path: named("one", "wm/hypr/user.lua")})
	svc.BeforeStage(failAt("bar"))
	if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "one"}); err == nil {
		t.Fatal("the removal was not cut short")
	}
	svc.BeforeStage(nil)
	for _, name := range []string{"one", "two"} {
		_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: named(name, "wm/hypr/user.lua"), TakeOver: true})
		if !errors.Is(err, deploy.ErrRemovalPending) || !strings.Contains(err.Error(), "kaiki pack remove one") {
			t.Errorf("apply %s: %v", name, err)
		}
	}
	applyPack(t, svc, deploy.PackOptions{Path: named("other", "wm/anim.json")})
	removePack(t, svc, "one")
	applyPack(t, svc, deploy.PackOptions{Path: named("two", "wm/hypr/user.lua")})
	removePack(t, svc, "two")
	if got := readStr(t, file); got != "-- mine\n" {
		t.Errorf("user.lua = %q", got)
	}
}

// An edited file that a removal kept may go to another pack; the removal cannot
// be undone from under that one, or both would own the file.
func TestRollbackOfARemovalUnderANewOwner(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	named := func(name string) string {
		pack := v2Pack(t, name, map[string]string{"wm/anim.json": name})
		mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "`+name+`"}`)
		return pack
	}
	applyPack(t, svc, deploy.PackOptions{Path: named("one")})
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "anim.json"), "edited")
	removed := removePack(t, svc, "one")
	later := applyPack(t, svc, deploy.PackOptions{Path: named("two")})
	_, err := svc.Rollback(t.Context(), deploy.RollbackOptions{SnapshotID: removed.SnapshotID})
	if !errors.Is(err, deploy.ErrLaterRun) || !strings.Contains(err.Error(), later.SnapshotID) {
		t.Errorf("err = %v, want ErrLaterRun naming %s", err, later.SnapshotID)
	}
}

// A font cache that takes long is no failure: the files are where they belong.
func TestASlowFontCacheIsOnlyANote(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	svc := deploy.New(deploy.Deps{
		HomeDir: home, ConfigDir: filepath.Join(home, ".config"), DataDir: filepath.Join(home, "data"), StateDir: filepath.Join(home, "state"),
		LookPath: func(string) (string, error) { return "/usr/bin/fc-cache", nil }, Runner: hangingRunner{},
	})
	svc.SetFontCacheWait(20 * time.Millisecond)
	path := v2Pack(t, "a", map[string]string{"themes/fonts/f/f.ttf": "font"})
	applied, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: path})
	if err != nil || !strings.Contains(strings.Join(applied.Notes, "\n"), "fc-cache") {
		t.Errorf("apply: notes %q, err %v", applied.Notes, err)
	}
	removed, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "a"})
	if err != nil || !strings.Contains(strings.Join(removed.Notes, "\n"), "fc-cache") {
		t.Errorf("remove: notes %q, err %v", removed.Notes, err)
	}
	if got := packs(t, svc); len(got) != 0 {
		t.Errorf("packs = %+v", got)
	}
}

type hangingRunner struct{}

func (hangingRunner) Run(ctx context.Context, _ string, _ ...string) (string, string, error) {
	<-ctx.Done()
	return "", "", ctx.Err()
}
