package deploy_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// packVersion applies the pack p with the files given, relative to the pack.
func packVersion(t *testing.T, svc *deploy.Service, files map[string]string, opts deploy.PackOptions) deploy.PackReport {
	t.Helper()
	opts.Path = v2Pack(t, "p", files)
	return applyPack(t, svc, opts)
}

func newVersionOf(t *testing.T, rep deploy.PackReport, path string) string {
	t.Helper()
	i := slices.IndexFunc(rep.Edited, func(e deploy.EditedFile) bool { return e.Path == path })
	if i < 0 {
		t.Fatalf("the report names no edited %s: %+v", path, rep.Edited)
	}
	return rep.Edited[i].NewVersion
}

func TestUpgradeRemovesWhatTheNewVersionDropped(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	user, list := filepath.Join(cfg, "hypr", "user.lua"), filepath.Join(cfg, "kaiki", "pkg_user.lst")
	mustWriteFile(t, user, "mine")
	mustWriteFile(t, list, "htop\n")
	original := userTree(t, home)
	old := map[string]string{
		"wm/hypr/user.lua": "one", "wm/hypr/user.d/a.lua": "one", "wm/hypr/user.d/b.lua": "one", "plugins/x/plugin.json": switchPlugin,
		"config/foo/a": "one", "config/foo/sub/b": "one", "config/bar/a": "one", "themes/fonts/f/f.ttf": "one",
		"packages/pkg_user.lst": "fd\nfoliate\nhtop\n", "packages/pkg_aur.lst": "mcomix\nmoved\n",
	}
	packVersion(t, svc, old, deploy.PackOptions{})
	before := userTree(t, home)
	next := map[string]string{"wm/hypr/user.d/b.lua": "two", "wm/hypr/user.d/c.lua": "two", "config/foo/a": "two", "packages/pkg_user.lst": "fd\nmoved\n"}

	// What --only leaves out was not dropped.
	packVersion(t, svc, map[string]string{"wm/anim.json": "{}"}, deploy.PackOptions{Modules: []string{deploy.PackModuleApps}})
	assertTree(t, "--only=apps", userTree(t, home), before)

	plan, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", next), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	assertTree(t, "a dry run", userTree(t, home), before)
	rep := packVersion(t, svc, next, deploy.PackOptions{})
	if len(plan.Actions) != len(rep.Actions) {
		t.Errorf("the plan has %d actions, the run %d", len(plan.Actions), len(rep.Actions))
	}
	want := maps.Clone(original)
	for rel, body := range map[string]string{
		"hypr/user.d/": "", "hypr/user.d/b.lua": "two", "hypr/user.d/c.lua": "two", "foo/": "", "foo/a": "two", "kaiki/pkg_user.lst": "htop\nfd\nmoved\n",
	} {
		want[".config/"+rel] = body
	}
	assertTree(t, "upgraded", userTree(t, home), want)
	if !slices.Equal(rep.DroppedPackages, []string{"foliate"}) || !slices.Equal(rep.DroppedAURPackages, []string{"mcomix"}) || barHas(t, cfg, "go") {
		t.Errorf("dropped packages = %q, %q", rep.DroppedPackages, rep.DroppedAURPackages)
	}
	if r := mustReceipt(t, cfg, "p"); len(r.Files) != 3 || len(r.Lists) != 1 || !slices.Equal(r.Lists[0].Lines, []string{"fd", "moved"}) {
		t.Errorf("receipt = %+v", r)
	}
	if again := packVersion(t, svc, next, deploy.PackOptions{}); len(again.Edited)+len(again.Kept)+len(again.Saved) != 0 {
		t.Errorf("applied again = %+v", again)
	}
	rollback(t, svc, "")
	rollback(t, svc, "")
	assertTree(t, "after undoing the upgrade", userTree(t, home), before)
	packVersion(t, svc, next, deploy.PackOptions{})
	packVersion(t, svc, map[string]string{}, deploy.PackOptions{})
	assertTree(t, "a version with nothing in it", userTree(t, home), original)
	packVersion(t, svc, next, deploy.PackOptions{})
	removePack(t, svc, "p")
	assertTree(t, "removed", userTree(t, home), original)
}

func TestUpgradeKeepsEditedFilesTheVersionDropped(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	user, lua := filepath.Join(cfg, "hypr", "user.lua"), filepath.Join(cfg, "hypr", "user.d", "a.lua")
	mustWriteFile(t, user, "mine")
	packVersion(t, svc, map[string]string{"wm/hypr/user.lua": "one", "wm/hypr/user.d/a.lua": "one", "wm/anim.json": "one"}, deploy.PackOptions{})
	mustWriteFile(t, user, "edit 1")
	mustWriteFile(t, lua, "edit 2")
	rep := packVersion(t, svc, map[string]string{"wm/anim.json": "one"}, deploy.PackOptions{})
	assertMissing(t, lua)
	if len(rep.Saved) != 1 || readStr(t, rep.Saved[0].SavedAs) != "edit 2" {
		t.Errorf("saved = %+v", rep.Saved)
	}
	if len(rep.Kept) != 1 || readStr(t, user) != "edit 1" || readStr(t, rep.Kept[0].Prior) != "mine" {
		t.Errorf("kept = %+v", rep.Kept)
	}
	// It is the user's file from now on.
	if got := ownedPaths(mustReceipt(t, cfg, "p")); len(got) != 1 {
		t.Errorf("the pack still owns %q", got)
	}
	removePack(t, svc, "p")
	if got := readStr(t, user); got != "edit 1" {
		t.Errorf("user.lua = %q", got)
	}
}

func TestUpgradeWithEdits(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home, lua, anim := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d", "a.lua"), filepath.Join(cfg, "kaiki", "anim.json")
	version := func(body string) map[string]string {
		return map[string]string{"wm/hypr/user.d/a.lua": body, "wm/anim.json": body, "wm/hypr/user.lua": "same"}
	}
	packVersion(t, svc, version("one"), deploy.PackOptions{})
	mustWriteFile(t, lua, "edit lua")
	mustWriteFile(t, anim, "edit anim")
	edited := userTree(t, home)

	// Only the user changed it.
	rep := packVersion(t, svc, version("one"), deploy.PackOptions{})
	assertTree(t, "the same version", userTree(t, home), edited)
	if newVersionOf(t, rep, lua) != "" || newVersionOf(t, rep, anim) != "" || len(rep.Backups) != 0 {
		t.Errorf("report = %+v", rep)
	}

	// Both did.
	plan, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", version("two")), DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	rep = packVersion(t, svc, version("two"), deploy.PackOptions{})
	assertTree(t, "a new version", userTree(t, home), edited)
	offer := newVersionOf(t, rep, lua)
	if offer != newVersionOf(t, plan, lua) || !strings.HasPrefix(offer, filepath.Join(home, ".local", "state", "kaiki", "packs", "p", "new")) || readStr(t, offer) != "two" || readStr(t, newVersionOf(t, rep, anim)) != "two" {
		t.Errorf("edited = %+v", rep.Edited)
	}
	for dir := range map[string]bool{filepath.Dir(lua): true, filepath.Dir(anim): true} {
		if left, _ := filepath.Glob(filepath.Join(dir, "*.kaiki-backup*")); len(left) != 0 {
			t.Errorf("left beside the file: %q", left)
		}
	}
	// It is said once, and the copy stays until it is of no use.
	rep = packVersion(t, svc, version("two"), deploy.PackOptions{})
	if newVersionOf(t, rep, lua) != "" || readStr(t, offer) != "two" {
		t.Errorf("edited = %+v", rep.Edited)
	}
	rep = packVersion(t, svc, version("three"), deploy.PackOptions{})
	if newVersionOf(t, rep, lua) != offer || readStr(t, offer) != "three" {
		t.Errorf("edited = %+v", rep.Edited)
	}
	rollback(t, svc, "")
	if got := readStr(t, offer); got != "two" {
		t.Errorf("the offer after a rollback = %q", got)
	}

	// The user asks for the pack's version of one file, and merges the other.
	_, err = svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", version("two")), ReplaceEdited: []string{"/nope"}})
	if !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("ApplyPack = %v", err)
	}
	mustWriteFile(t, anim, "two")
	rep = packVersion(t, svc, version("two"), deploy.PackOptions{ReplaceEdited: []string{lua}})
	if readStr(t, lua) != "two" || len(rep.Edited) != 0 || len(rep.Backups) != 0 || len(rep.Saved) != 1 || readStr(t, rep.Saved[0].SavedAs) != "edit lua" {
		t.Errorf("report = %+v", rep)
	}
	assertMissing(t, offer)
	if r := mustReceipt(t, cfg, "p"); len(r.Offers) != 0 {
		t.Errorf("offers = %+v", r.Offers)
	}
	rollback(t, svc, "")
	if readStr(t, lua) != "edit lua" || readStr(t, offer) != "two" {
		t.Error("the rollback did not bring the edit back")
	}
	assertMissing(t, rep.Saved[0].SavedAs)

	// Removing the pack later judges the file as it should.
	removed := removePack(t, svc, "p")
	assertMissing(t, offer)
	assertMissing(t, lua)
	if len(removed.Saved) != 1 || readStr(t, removed.Saved[0].SavedAs) != "edit lua" {
		t.Errorf("removal = %+v", removed)
	}
}

func TestReplaceAllEditedKeepsEveryEdit(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	files := map[string]string{"wm/hypr/user.lua": "one", "wm/anim.json": "one", "themes/t.json": "one"}
	paths := []string{filepath.Join(cfg, "hypr", "user.lua"), filepath.Join(cfg, "kaiki", "anim.json"), filepath.Join(cfg, "kaiki", "themes", "t.json")}
	packVersion(t, svc, files, deploy.PackOptions{})
	for _, path := range paths {
		mustWriteFile(t, path, "edit "+filepath.Base(path))
	}
	rep := packVersion(t, svc, files, deploy.PackOptions{ReplaceEdited: []string{deploy.ReplaceAllEdited}})
	for _, path := range paths {
		i := slices.IndexFunc(rep.Saved, func(f deploy.SavedFile) bool { return f.Path == path })
		if readStr(t, path) != "one" || i < 0 || readStr(t, rep.Saved[i].SavedAs) != "edit "+filepath.Base(path) {
			t.Errorf("%s = %q, saved = %+v", path, readStr(t, path), rep.Saved)
		}
	}
}

// What KaikiDE rewrote is no edit, and hypridle.conf follows its own rule.
func TestUpgradeOverWhatKaikiRewrote(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home, anim, idle := filepath.Dir(cfg), filepath.Join(cfg, "kaiki", "anim.json"), filepath.Join(cfg, "hypr", "hypridle.conf")
	version := func(body string) map[string]string {
		return map[string]string{"wm/anim.json": body, "wm/hypridle.conf": "# " + body + "\n"}
	}
	packVersion(t, svc, version("one"), deploy.PackOptions{})
	r := &orderRun{t: t, home: home, cfg: cfg}
	if err := r.guard().Carry(anim, func() error { return os.WriteFile(anim, []byte("one+1"), 0o600) }); err != nil {
		t.Fatal(err)
	}
	rep := packVersion(t, svc, version("two"), deploy.PackOptions{})
	if len(rep.Edited) != 0 || readStr(t, anim) != "two" || readStr(t, idle) != "# two\n" {
		t.Errorf("edited = %+v, anim %q, hypridle %q", rep.Edited, readStr(t, anim), readStr(t, idle))
	}
	mustWriteFile(t, idle, "# mine\n")
	rep = packVersion(t, svc, version("three"), deploy.PackOptions{})
	if readStr(t, idle) != "# mine\n" || readStr(t, newVersionOf(t, rep, idle)) != "# three\n" {
		t.Errorf("edited = %+v, hypridle %q", rep.Edited, readStr(t, idle))
	}
}

func TestUpgradeOfAConfigDirectory(t *testing.T) {
	t.Parallel()
	one := map[string]string{"config/nvim/init.lua": "one", "config/nvim/lua/a.lua": "one", "config/nvim/lua/old.lua": "one"}
	two := map[string]string{"config/nvim/init.lua": "two", "config/nvim/lua/a.lua": "one", "config/nvim/lua/new.lua": "two"}
	upgraded := map[string]string{"init.lua": "two", "lua/a.lua": "one", "lua/new.lua": "two"}
	for name, tc := range map[string]struct {
		mine, change map[string]string
		blocked      string
		replaced     map[string]string
	}{
		"untouched":                     {replaced: upgraded},
		"an edited file":                {change: map[string]string{"lua/a.lua": "edit"}, blocked: "lua/a.lua", replaced: upgraded},
		"an edited file it dropped":     {change: map[string]string{"lua/old.lua": "edit"}, blocked: "lua/old.lua", replaced: upgraded},
		"a new file":                    {change: map[string]string{"lua/mine.lua": "edit"}, blocked: "lua/mine.lua", replaced: map[string]string{"init.lua": "two", "lua/a.lua": "one", "lua/new.lua": "two", "lua/mine.lua": "edit"}},
		"a new file in the way":         {change: map[string]string{"lua/new.lua": "edit"}, blocked: "lua/new.lua", replaced: upgraded},
		"the user's from before":        {mine: map[string]string{"x.lua": "mine"}, replaced: map[string]string{"init.lua": "two", "lua/a.lua": "one", "lua/new.lua": "two", "x.lua": "mine"}},
		"one from before in the way":    {mine: map[string]string{"lua/new.lua": "mine"}, blocked: "lua/new.lua", replaced: upgraded},
		"edited, but as the new one is": {change: map[string]string{"init.lua": "two"}, blocked: "init.lua", replaced: upgraded},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc, cfg := packV2Home(t)
			nvim := filepath.Join(cfg, "nvim")
			tree := func() map[string]string {
				files := make(map[string]string)
				for rel, body := range userTree(t, cfg) {
					if in, ok := strings.CutPrefix(rel, "nvim/"); ok && body != "" {
						files[in] = body
					}
				}
				return files
			}
			for rel, body := range tc.mine {
				mustWriteFile(t, filepath.Join(nvim, rel), body)
			}
			packVersion(t, svc, one, deploy.PackOptions{ReplaceConfig: []string{"nvim"}})
			for rel, body := range tc.change {
				mustWriteFile(t, filepath.Join(nvim, rel), body)
			}
			before := tree()
			if rep := packVersion(t, svc, one, deploy.PackOptions{}); len(rep.ConfigSkipped) != 0 {
				t.Errorf("the same version: %+v", rep.ConfigSkipped)
			}
			assertTree(t, "the same version", tree(), before)
			rep := packVersion(t, svc, two, deploy.PackOptions{})
			if tc.blocked == "" {
				assertTree(t, "upgraded", tree(), tc.replaced)
				return
			}
			assertTree(t, "left alone", tree(), before)
			if len(rep.ConfigSkipped) != 1 || !slices.Contains(rep.ConfigSkipped[0].Existing, tc.blocked) || !rep.ConfigSkipped[0].Replaceable {
				t.Fatalf("skipped = %+v", rep.ConfigSkipped)
			}
			offered := rep.ConfigSkipped[0].NewVersion
			if readStr(t, filepath.Join(offered, "init.lua")) != "two" || readStr(t, filepath.Join(offered, "lua", "new.lua")) != "two" {
				t.Errorf("the new version is not in %q", offered)
			}
			all := (&orderRun{t: t, home: filepath.Dir(cfg), cfg: cfg}).allEdits()
			rep = packVersion(t, svc, two, deploy.PackOptions{ReplaceConfig: []string{"nvim"}})
			assertTree(t, "replaced", tree(), tc.replaced)
			assertMissing(t, offered)
			(&orderRun{t: t, home: filepath.Dir(cfg), cfg: cfg, log: name}).assertEditsSomewhere(all)
			rollback(t, svc, "")
			assertTree(t, "undone", tree(), before)
			if got := readStr(t, filepath.Join(offered, "init.lua")); got != "two" {
				t.Errorf("the offer after the rollback = %q", got)
			}
		})
	}
}

func applyStages() []string {
	return []string{"snapshot", "open", "dropped", "files", "clear", "others", "close", "copies", "record"}
}

func TestAnUpgradeCutShort(t *testing.T) {
	t.Parallel()
	one := map[string]string{"wm/hypr/user.d/a.lua": "one", "wm/hypr/user.d/old.lua": "one", "themes/t.json": "one", "themes/edited.json": "one", "wm/hypr/user.lua": "one", "packages/pkg_user.lst": "fd\nfoliate\n"}
	two := map[string]string{"wm/hypr/user.d/a.lua": "two", "wm/hypr/user.d/new.lua": "two", "themes/t.json": "two", "themes/edited.json": "two", "packages/pkg_user.lst": "fd\njq\n"}
	for _, stage := range applyStages()[1:] {
		t.Run(stage, func(t *testing.T) {
			t.Parallel()
			trees := make(map[string]map[string]string)
			for _, cut := range []bool{false, true} {
				svc, cfg := packV2Home(t)
				home := filepath.Dir(cfg)
				mustWriteFile(t, filepath.Join(cfg, "hypr", "user.lua"), "mine")
				original := userTree(t, home)
				packVersion(t, svc, one, deploy.PackOptions{})
				mustWriteFile(t, filepath.Join(cfg, "kaiki", "themes", "edited.json"), "edit")
				before := userTree(t, home)
				if cut {
					svc.BeforeStage(failAt(stage))
					_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", two)})
					svc.BeforeStage(nil)
					if !errors.Is(err, errKilled) {
						t.Fatalf("ApplyPack = %v", err)
					}
					rollback(t, svc, "")
					assertTree(t, "undone", userTree(t, home), before)
					svc.BeforeStage(failAt(stage))
					_, _ = svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", two)})
					svc.BeforeStage(nil)
				}
				rep := packVersion(t, svc, two, deploy.PackOptions{})
				told := stage == "copies" || stage == "record" || newVersionOf(t, rep, filepath.Join(cfg, "kaiki", "themes", "edited.json")) != ""
				if len(rep.Edited) != 1 || !told {
					t.Errorf("cut %v: edited = %+v", cut, rep.Edited)
				}
				trees[map[bool]string{false: "whole", true: "cut"}[cut]] = userTree(t, home)
				if r := mustReceipt(t, cfg, "p"); len(r.Files) != 4 || slices.ContainsFunc(r.Files, func(f receipt.File) bool { return len(f.Earlier) != 0 }) {
					t.Errorf("cut %v: receipt = %+v", cut, r)
				}
				removed := removePack(t, svc, "p")
				if len(removed.Kept) != 1 || len(removed.Saved) != 0 {
					t.Errorf("cut %v: removal kept %+v, saved %+v", cut, removed.Kept, removed.Saved)
				}
				original[".config/kaiki/themes/edited.json"], original[".config/kaiki/themes/"] = "edit", ""
				assertTree(t, "removed", userTree(t, home), original)
			}
			assertTree(t, "cut and finished", trees["cut"], trees["whole"])
		})
	}
}

// A file dropped by a pack that had taken it over goes back to the earlier owner.
func TestUpgradeGivesBackWhatWasTakenOver(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	user, lua := filepath.Join(cfg, "hypr", "user.lua"), filepath.Join(cfg, "hypr", "user.d", "a.lua")
	mustWriteFile(t, user, "mine")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "one", map[string]string{"wm/hypr/user.lua": "one", "wm/hypr/user.d/a.lua": "one"})})
	packVersion(t, svc, map[string]string{"wm/hypr/user.lua": "two", "wm/hypr/user.d/a.lua": "two"}, deploy.PackOptions{TakeOver: true})
	rep := packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "two"}, deploy.PackOptions{})
	if len(rep.Returned) != 1 || readStr(t, user) != "one" {
		t.Errorf("returned = %+v, user.lua = %q", rep.Returned, readStr(t, user))
	}
	if list := packs(t, svc); list[0].Files != 1 || !slices.Equal(list[0].LostTo, []string{"p"}) {
		t.Errorf("list = %+v", list)
	}
	rep = packVersion(t, svc, map[string]string{"wm/anim.json": "two"}, deploy.PackOptions{})
	if len(rep.Returned) != 1 || readStr(t, lua) != "one" {
		t.Errorf("returned = %+v, a.lua = %q", rep.Returned, readStr(t, lua))
	}
	if list := packs(t, svc); list[0].Files != 2 || len(list[0].LostTo) != 0 {
		t.Errorf("list = %+v", list)
	}
	// A pack in the middle of the line that drops the file is passed over.
	packVersion(t, svc, map[string]string{"wm/hypr/user.lua": "two"}, deploy.PackOptions{TakeOver: true})
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "three", map[string]string{"wm/hypr/user.lua": "three"}), TakeOver: true})
	packVersion(t, svc, map[string]string{"wm/anim.json": "two"}, deploy.PackOptions{})
	removePack(t, svc, "three")
	if got := readStr(t, user); got != "one" {
		t.Errorf("user.lua = %q", got)
	}
}

// A path that cannot be read stops neither the upgrade nor the next one.
func TestUpgradePastAnUnreadableFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	a, b := filepath.Join(cfg, "hypr", "user.d", "a.lua"), filepath.Join(cfg, "hypr", "user.d", "b.lua")
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "one", "wm/hypr/user.d/b.lua": "one", "wm/anim.json": "one"}, deploy.PackOptions{})
	for _, path := range []string{a, b} {
		if err := os.Chmod(path, 0); err != nil {
			t.Fatal(err)
		}
	}
	rep := packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "two", "wm/anim.json": "two"}, deploy.PackOptions{})
	if readStr(t, newVersionOf(t, rep, a)) != "two" || len(rep.Kept) != 1 || rep.Kept[0].Path != b || readStr(t, filepath.Join(cfg, "kaiki", "anim.json")) != "two" {
		t.Errorf("report = %+v", rep)
	}
	if got := ownedPaths(mustReceipt(t, cfg, "p")); !slices.Contains(got, b) {
		t.Errorf("nobody owns b.lua any more: %q", got)
	}
	for _, path := range []string{a, b} {
		if err := os.Chmod(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "two", "wm/anim.json": "two"}, deploy.PackOptions{})
	assertMissing(t, b)
}

// A version without the file was cut short after it had put the user's back. The
// next one that has the file must not take that for an edit.
func TestUpgradeAfterACutShortDrop(t *testing.T) {
	t.Parallel()
	for _, stage := range []string{"files", "clear", "others", "close"} {
		svc, cfg := packV2Home(t)
		user := filepath.Join(cfg, "hypr", "user.lua")
		mustWriteFile(t, user, "mine")
		packVersion(t, svc, map[string]string{"wm/hypr/user.lua": "one"}, deploy.PackOptions{})
		svc.BeforeStage(failAt(stage))
		if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/anim.json": "two"})}); !errors.Is(err, errKilled) {
			t.Fatalf("ApplyPack = %v", err)
		}
		svc.BeforeStage(nil)
		rep := packVersion(t, svc, map[string]string{"wm/hypr/user.lua": "three"}, deploy.PackOptions{})
		if len(rep.Edited) != 0 || readStr(t, user) != "three" {
			t.Errorf("%s: edited = %+v, user.lua = %q", stage, rep.Edited, readStr(t, user))
		}
		removePack(t, svc, "p")
		if got := readStr(t, user); got != "mine" {
			t.Errorf("%s: user.lua = %q", stage, got)
		}
	}
}

// Two files that replaced the same content share its copy, which stays while one
// of them needs it.
func TestUpgradeKeepsASharedCopy(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	user, anim := filepath.Join(cfg, "hypr", "user.lua"), filepath.Join(cfg, "kaiki", "anim.json")
	mustWriteFile(t, user, "mine")
	mustWriteFile(t, anim, "mine")
	packVersion(t, svc, map[string]string{"wm/hypr/user.lua": "one"}, deploy.PackOptions{})
	packVersion(t, svc, map[string]string{"wm/anim.json": "two"}, deploy.PackOptions{})
	removePack(t, svc, "p")
	if readStr(t, user) != "mine" || readStr(t, anim) != "mine" {
		t.Errorf("user.lua = %q, anim.json = %q", readStr(t, user), readStr(t, anim))
	}
}

// What the user writes into an offered version is theirs too.
func TestUpgradeLeavesAnEditedOfferAlone(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	anim := filepath.Join(cfg, "kaiki", "anim.json")
	packVersion(t, svc, map[string]string{"wm/anim.json": "one"}, deploy.PackOptions{})
	mustWriteFile(t, anim, "edit")
	first := newVersionOf(t, packVersion(t, svc, map[string]string{"wm/anim.json": "two"}, deploy.PackOptions{}), anim)
	mustWriteFile(t, first, "merged")
	second := newVersionOf(t, packVersion(t, svc, map[string]string{"wm/anim.json": "three"}, deploy.PackOptions{}), anim)
	if first == second || readStr(t, first) != "merged" || readStr(t, second) != "three" {
		t.Errorf("offers: %s = %q, %s = %q", first, readStr(t, first), second, readStr(t, second))
	}
	mustWriteFile(t, second, "merged 2")
	rep := removePack(t, svc, "p")
	if readStr(t, first) != "merged" || readStr(t, second) != "merged 2" || !slices.ContainsFunc(rep.Kept, func(k deploy.KeptFile) bool { return k.Path == second }) {
		t.Errorf("removal = %+v", rep.Kept)
	}
}

// The old output of a pack from before receipts is no edit, also when the first
// apply that records it is cut short.
func TestFirstRecordedUpgradeCutShort(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	user := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, user, "mine")
	installWithoutReceipt(t, svc, cfg, v2Pack(t, "p", map[string]string{"wm/hypr/user.lua": "one"}))
	// Without the ledger only the receipt can tell.
	if err := os.Remove(filepath.Join(filepath.Dir(cfg), ".local", "state", "kaiki", "written.json")); err != nil {
		t.Fatal(err)
	}
	two := map[string]string{"wm/hypr/user.lua": "two"}
	svc.BeforeStage(failAt("files"))
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "p", two)}); !errors.Is(err, errKilled) {
		t.Fatalf("ApplyPack = %v", err)
	}
	svc.BeforeStage(nil)
	if rep := packVersion(t, svc, two, deploy.PackOptions{}); len(rep.Edited) != 0 || readStr(t, user) != "two" {
		t.Errorf("edited = %+v, user.lua = %q", rep.Edited, readStr(t, user))
	}
	removePack(t, svc, "p")
	if got := readStr(t, user); got != "mine" {
		t.Errorf("user.lua = %q", got)
	}
}

// A pack takes a file back from one that never got to write its own version.
func TestTakeBackAfterACutShortTakeOver(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := map[string]string{"wm/hypr/user.lua": "one"}
	packVersion(t, svc, lua, deploy.PackOptions{})
	svc.BeforeStage(failAt("files"))
	_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "two", map[string]string{"wm/hypr/user.lua": "two"}), TakeOver: true})
	if !errors.Is(err, errKilled) {
		t.Fatalf("ApplyPack = %v", err)
	}
	svc.BeforeStage(nil)
	packVersion(t, svc, map[string]string{"wm/hypr/user.lua": "one again"}, deploy.PackOptions{TakeOver: true})
	if got := priorOf(t, cfg, mustReceipt(t, cfg, "p"), filepath.Join(cfg, "hypr", "user.lua")); got != "" {
		t.Errorf("the pack recorded its own %q as what it replaced", got)
	}
}

// Two edits of one file can need a place at once: the one on disk and the one
// that a pack whose removal was cut short still holds.
func TestRemovalSavesBothEditsOfAFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home, lua := filepath.Dir(cfg), filepath.Join(cfg, "hypr", "user.d", "a.lua")
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "one"}, deploy.PackOptions{})
	mustWriteFile(t, lua, "edit 1")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "two", map[string]string{"wm/hypr/user.d/a.lua": "two"}), TakeOver: true})
	svc.BeforeStage(failAt("receipt"))
	if _, err := svc.RemovePack(t.Context(), deploy.RemoveOptions{Name: "two"}); !errors.Is(err, errKilled) {
		t.Fatalf("RemovePack = %v", err)
	}
	svc.BeforeStage(nil)
	mustWriteFile(t, lua, "edit 2")
	all := map[string]string{"1": "edit 1", "2": "edit 2"}
	removePack(t, svc, "p")
	r := &orderRun{t: t, home: home, cfg: cfg, log: "one removed"}
	r.assertEditsSomewhere(all)
	removePack(t, svc, "two")
	r.log = "both removed"
	r.assertEditsSomewhere(all)
}

// Edits are named by where they stand. A new file of a disabled pack has to find its place free, switched on or off.
func TestUpgradeOfADisabledPack(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	home := filepath.Dir(cfg)
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "one"}, deploy.PackOptions{})
	if _, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	mustWriteFile(t, filepath.Join(cfg, "hypr", "user.d", "b.lua"), "mine")
	off := filepath.Join(cfg, "hypr", "user.d", "a.lua.off")
	mustWriteFile(t, off, "edit")
	rep := packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "one and a half"}, deploy.PackOptions{ReplaceEdited: []string{off}})
	if readStr(t, off) != "one and a half" || len(rep.Saved) != 1 {
		t.Errorf("a.lua.off = %q, saved = %+v", readStr(t, off), rep.Saved)
	}
	before := userTree(t, home)
	two := v2Pack(t, "p", map[string]string{"wm/hypr/user.d/a.lua": "two", "wm/hypr/user.d/b.lua": "two"})
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: two}); !errors.Is(err, deploy.ErrInTheWay) || !strings.Contains(err.Error(), "b.lua") {
		t.Errorf("ApplyPack = %v", err)
	}
	assertTree(t, "refused", userTree(t, home), before)
}

// A take-over from a disabled pack that was cut short leaves its file switched
// off beside the new one. It goes with the disabled pack.
func TestRemovalClearsWhatATakeOverLeftOff(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	off := filepath.Join(cfg, "hypr", "user.d", "a.lua.off")
	packVersion(t, svc, map[string]string{"wm/hypr/user.d/a.lua": "one"}, deploy.PackOptions{})
	if _, err := svc.SwitchPack(t.Context(), deploy.SwitchOptions{Name: "p"}); err != nil {
		t.Fatal(err)
	}
	svc.BeforeStage(failAt("clear"))
	_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, "two", map[string]string{"wm/hypr/user.d/a.lua": "two"}), TakeOver: true})
	svc.BeforeStage(nil)
	if got := readStr(t, off); !errors.Is(err, errKilled) || got != "one" {
		t.Fatalf("ApplyPack = %v, a.lua.off = %q", err, got)
	}
	removePack(t, svc, "p")
	assertMissing(t, off)
}
