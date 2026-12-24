package deploy_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// orderRun plays one random sequence. Every file says who wrote it: a pack
// writes "<pack> <version>", the user "mine" or "edit <n>", and a theme switch
// adds "+<n>" to what it finds.
type orderRun struct {
	t    *testing.T
	rng  *rand.Rand
	svc  *deploy.Service
	home string
	cfg  string
	ids  []string
	// deploys are the ids of the runs of deploy apply.
	deploys map[string]bool
	// removals are the ids of the runs that removed a pack.
	removals []string
	// editBeforeRemove has half of the removals meet an edited file.
	editBeforeRemove bool
	log              string
	// legacy plays KaikiDE 0.4: no receipts, and snapshots that name no pack.
	legacy bool
	// recorded says there never was a run without receipts.
	recorded bool
	// ever holds the text of every edit the user has not given up, and renamed the
	// Hyprland files they switched on or off by hand.
	ever    map[string]bool
	renamed map[string]bool
	// spoiled are the files that a removal could not read.
	spoiled map[string]bool
	// sharing has two packs that both bring the same files.
	sharing bool
	// onlyLua leaves out edits of files that stay when their pack goes.
	onlyLua bool
}

// packFiles is a random version of a pack: up to half of its files are left out,
// and each is one of three versions.
func (r *orderRun) packFiles(name string) map[string]string {
	files := map[string][]string{
		"one":   {"wm/hypr/user.lua", "wm/hypr/user.d/a.lua", "wm/anim.json", "config/nvim/init.lua", "config/nvim/lua/a.lua", "config/nvim/lua/b.lua", "apps/templates/t.tmpl", "plugins/ps/plugin.json", "wm/hypridle.conf", "themes/fonts/f.ttf"},
		"two":   {"wm/waybar/style.css", "wm/hypr/user.d/b.lua", "wm/anim.json", "wm/overlay.json", "config/kitty/theme.conf", "wm/hypr/user.d/shared.lua", "plugins/ps/plugin.json", "themes/fonts/f.ttf"},
		"three": {"wm/hypr/user.lua", "wm/waybar/style.css", "wm/hypr/user.d/c.lua", "wm/desktop.json", "wm/ui.json", "wm/hypr/user.d/shared.lua", "apps/templates/t.tmpl", "wm/hypridle.conf", "themes/fonts/f.ttf"},
	}[name]
	drop := r.rng.IntN(5) // of ten files so many are left out
	if r.sharing {
		files, drop = []string{"wm/hypr/user.d/shared.lua", "wm/hypr/user.d/" + name[:1] + ".lua", "plugins/ps/plugin.json", "themes/fonts/f.ttf"}, 1
	}
	out := map[string]string{"packages/pkg_user.lst": fmt.Sprintf("%s\n%s-%d\ncommon\n", name, name, r.rng.IntN(2))}
	for _, rel := range files {
		if r.rng.IntN(10) >= drop {
			out[rel] = wrap(rel, fmt.Sprintf("%s %d", name, r.rng.IntN(3)))
		}
	}
	return out
}

func (r *orderRun) apply() {
	name := []string{"one", "two", "three"}[r.rng.IntN(3)]
	if r.sharing {
		name = []string{"one", "two"}[r.rng.IntN(2)]
	}
	folder := name + []string{"", "-main", "-0.2"}[r.rng.IntN(3)]
	pack := v2Pack(r.t, folder, r.packFiles(name))
	mustWriteFile(r.t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "`+name+`"}`)
	opts := deploy.PackOptions{Path: pack, TakeOver: r.legacy || r.sharing || r.rng.IntN(2) == 0}
	stage := ""
	if !r.legacy {
		stage = r.vary(name, &opts)
	}
	for _, at := range []string{stage, ""} {
		if !r.applyOnce(folder, opts, at) || at == "" || r.rng.IntN(4) == 0 {
			return // done, refused, or it stays cut short
		}
		r.log += ", again"
	}
}

// assertSameReport compares what a dry run said with what the run did.
func (r *orderRun) assertSameReport(plan deploy.PackReport, planErr error, rep deploy.PackReport) {
	r.t.Helper()
	statuses := strings.NewReplacer("dry-run", "applied", "would-remove", "removed", "would-restore", "restored", "would-change", "changed", "would-move", "moved")
	told := func(rep deploy.PackReport) string {
		var b strings.Builder
		for _, a := range rep.Actions {
			fmt.Fprintf(&b, "%s %s %s\n", statuses.Replace(a.Status), a.Path, a.Detail)
		}
		fmt.Fprintf(&b, "%+v\n%+v\n%+v\n%+v\n%+v\n%+v\n%v\n%v", rep.Edited, rep.Kept, rep.KeptDirs, rep.Saved, rep.Returned, rep.ConfigSkipped, rep.DroppedPackages, rep.Backups)
		return b.String()
	}
	if want, got := told(plan), told(rep); planErr != nil || want != got {
		r.t.Errorf("%s: the dry run (%v) said\n%s\nand the run\n%s", r.log, planErr, want, got)
	}
}

// vary edits files of the pack before an apply, picks its flags, and the stage
// at which it is cut short.
func (r *orderRun) vary(name string, opts *deploy.PackOptions) (stage string) {
	if r.rng.IntN(2) == 0 {
		stage = applyStages()[r.rng.IntN(len(applyStages()))]
		if r.rng.IntN(3) == 0 {
			stage = readOnly + r.unwritable()
		}
	}
	installed := slices.ContainsFunc(packs(r.t, r.svc), func(p deploy.InstalledPack) bool { return p.Name == name })
	if installed && r.rng.IntN(3) == 0 {
		if r.onlyLua {
			r.editUserD()
		} else {
			r.editOneOf(name)
		}
	}
	if r.rng.IntN(4) == 0 {
		opts.ReplaceEdited = []string{deploy.ReplaceAllEdited}
	}
	if r.rng.IntN(5) == 0 {
		opts.Modules = []string{deploy.PackModuleWM}
	} else if _, err := os.Stat(filepath.Join(opts.Path, "config", "nvim")); err == nil && r.rng.IntN(3) == 0 {
		opts.ReplaceConfig = []string{"nvim"}
	}
	return stage
}

// applyOnce reports whether the run was cut short.
func (r *orderRun) applyOnce(folder string, opts deploy.PackOptions, stage string) bool {
	edits := r.allEdits()
	dry := opts
	dry.DryRun = true
	plan, planErr := r.svc.ApplyPack(r.t.Context(), dry)
	unlock := r.breakAt(stage)
	rep, err := r.svc.ApplyPack(r.t.Context(), opts)
	unlock()
	r.log += fmt.Sprintf(", apply %s %q (%v)", folder, stage, err != nil)
	if refused(err) {
		return false
	}
	if err != nil && !errors.Is(err, errKilled) && (!strings.HasPrefix(stage, readOnly) || !errors.Is(err, fs.ErrPermission)) {
		r.t.Fatalf("%s: %v", r.log, err)
	}
	if rep.SnapshotID != "" {
		r.ids = append(r.ids, rep.SnapshotID)
	}
	if err == nil {
		r.assertCarriedOut(rep.Actions)
	}
	if r.legacy {
		r.forgetLost() // KaikiDE 0.4 went by other rules
		makeLegacy(r.t, r.svc, r.home, rep.SnapshotID)
		return false
	}
	if err == nil {
		r.assertSameReport(plan, planErr, rep)
	}
	r.assertEditsSomewhere(edits)
	for _, e := range rep.Edited {
		if body := unwrap(readStr(r.t, e.Path)); err == nil && !strings.HasPrefix(body, "edit ") && !strings.Contains(body, "+") {
			r.t.Errorf("%s: %s is called edited and holds %q", r.log, e.Path, body)
		}
	}
	return err != nil
}

// refused are the answers a command may give after which nothing has changed.
func refused(err error) bool {
	return slices.ContainsFunc([]error{
		deploy.ErrPathOwned, deploy.ErrRemovalPending, deploy.ErrSwitchPending, deploy.ErrPackDisabled, deploy.ErrInTheWay, deploy.ErrPackNotInstalled, deploy.ErrLaterRun,
	}, func(target error) bool { return errors.Is(err, target) })
}

// toggle switches a pack off or on, at times in two goes.
// betweenPacks reports a file that an unfinished run takes from another pack.
// Renamed then, it is a file no record knows, and stays.
func (r *orderRun) betweenPacks(path string) bool {
	receipts, _, err := packReceipts(r.cfg).List()
	if err != nil {
		r.t.Fatal(err)
	}
	return slices.ContainsFunc(receipts, func(rec receipt.Receipt) bool {
		return rec.Status == receipt.StatusPending && slices.ContainsFunc(rec.Files, func(f receipt.File) bool {
			return f.Path == path && f.TakenFrom != nil
		})
	})
}

// awaitsFiles reports a pack whose files an unfinished run of another one may have
// put back already. When it is switched before that run is finished, the file is
// in both places.
func (r *orderRun) awaitsFiles(name string) bool {
	receipts, _, err := packReceipts(r.cfg).List()
	if err != nil {
		r.t.Fatal(err)
	}
	return slices.ContainsFunc(receipts, func(rec receipt.Receipt) bool {
		return rec.Status == receipt.StatusPending && slices.ContainsFunc(rec.Files, func(f receipt.File) bool {
			return f.TakenFrom != nil && f.TakenFrom.Pack == name
		})
	})
}

func (r *orderRun) toggle() {
	installed := packs(r.t, r.svc)
	if r.legacy || len(installed) == 0 {
		return
	}
	pack, edits := installed[r.rng.IntN(len(installed))], r.edits()
	if r.awaitsFiles(pack.Name) {
		return
	}
	on, stage := !pack.Enabled, switchStages()[r.rng.IntN(len(switchStages()))]
	r.log += fmt.Sprintf(", switch %s to %v, cut at %q", pack.Name, on, stage)
	for _, at := range []string{stage, ""} {
		r.svc.BeforeStage(failAt(at))
		rep, err := r.svc.SwitchPack(r.t.Context(), deploy.SwitchOptions{Name: pack.Name, On: on})
		r.svc.BeforeStage(nil)
		if err != nil && !errors.Is(err, errKilled) && !refused(err) {
			r.t.Fatalf("%s: %v", r.log, err)
		}
		if rep.SnapshotID != "" && !slices.Contains(r.ids, rep.SnapshotID) {
			r.ids = append(r.ids, rep.SnapshotID)
		}
		if err == nil && !rep.Unchanged && pack.Status == "installed" { // else a file may never have been written
			r.assertCarriedOut(rep.Actions)
		}
		if !errors.Is(err, errKilled) || r.rng.IntN(3) == 0 {
			break // done, or it stays cut short
		}
		r.log += ", again"
	}
	r.assertEditsStay(edits)
}

func (r *orderRun) deploy() {
	rep, err := r.svc.Apply(r.t.Context(), deploy.ApplyOptions{SkipSystemd: true})
	if err != nil {
		r.t.Fatal(err)
	}
	r.ids = append(r.ids, rep.SnapshotID)
	r.deploys[rep.SnapshotID] = true
	r.log += ", deploy"
}

func (r *orderRun) rollback() {
	if len(r.ids) == 0 {
		return
	}
	r.rollbackRun(len(r.ids) - 1 - r.rng.IntN(min(3, len(r.ids))))
}

func (r *orderRun) rollbackRun(i int) {
	edits, all := r.edits(), r.allEdits()
	id := r.ids[i]
	_, err := r.svc.Rollback(r.t.Context(), deploy.RollbackOptions{SnapshotID: id})
	r.log += fmt.Sprintf(", rollback %d of %d (%v)", i+1, len(r.ids), err != nil)
	if err == nil {
		r.ids = slices.Delete(r.ids, i, i+1)
	} else if !refused(err) {
		r.t.Fatalf("%s: %v", r.log, err)
	}
	switch {
	case slices.Contains(r.removals, id):
		// What the removal had put back is again what the pack replaced.
		r.assertEditsSomewhere(all)
	case r.deploys[id]:
		r.forgetLost()
	default:
		// Undoing one deploy apply restores its files whatever they hold by now.
		r.assertEditsStay(edits)
	}
}

// remove takes a pack away, at times in two goes.
func (r *orderRun) remove() {
	if r.legacy {
		return
	}
	name := []string{"one", "two", "three"}[r.rng.IntN(3)]
	if installed := packs(r.t, r.svc); len(installed) > 0 {
		name = installed[r.rng.IntN(len(installed))].Name
		if r.editBeforeRemove && r.rng.IntN(2) == 0 {
			r.editOneOf(name)
		}
		if r.editBeforeRemove && r.rng.IntN(4) == 0 {
			defer r.spoil(name)()
		}
	}
	stage, edits := removeStages()[r.rng.IntN(len(removeStages()))], r.allEdits()
	r.svc.BeforeStage(failAt(stage))
	rep, err := r.svc.RemovePack(r.t.Context(), deploy.RemoveOptions{Name: name})
	r.svc.BeforeStage(nil)
	r.log += fmt.Sprintf(", remove %s, cut at %q", name, stage)
	if err == nil {
		r.assertCarriedOut(rep.Actions)
	}
	if refused(err) {
		return
	}
	if rep.SnapshotID != "" && !slices.Contains(r.ids, rep.SnapshotID) { // a resumed run has none of its own
		r.ids, r.removals = append(r.ids, rep.SnapshotID), append(r.removals, rep.SnapshotID)
	}
	if err != nil && r.rng.IntN(3) > 0 { // else it stays cut short
		again, err := r.svc.RemovePack(r.t.Context(), deploy.RemoveOptions{Name: name})
		if err != nil && !refused(err) {
			r.t.Fatalf("%s: %v", r.log, err)
		}
		if again.SnapshotID != "" && again.SnapshotID != rep.SnapshotID {
			r.ids, r.removals = append(r.ids, again.SnapshotID), append(r.removals, again.SnapshotID)
		}
		r.log += ", again"
	}
	r.assertEditsSomewhere(edits)
	if r.editBeforeRemove && len(rep.Saved) > 0 && r.rng.IntN(2) == 0 {
		// The user writes the file anew and only then undoes the removal.
		r.write(rep.Saved[0].Path)
		r.log += ", new " + filepath.Base(rep.Saved[0].Path)
		r.rollbackRun(len(r.ids) - 1)
	}
}

// assertEditsSomewhere allows for an edited file that a removal moved to the
// saved ones, or that is what a pack replaced or an apply made a backup of.
func (r *orderRun) assertEditsSomewhere(edits map[string]string) {
	r.t.Helper()
	var paths []string
	err := filepath.WalkDir(r.home, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.Contains(path, "/deploy/backups/") {
			return err // a snapshot goes with its rollback
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		r.t.Fatal(err)
	}
	now := make(map[string]bool)
	for _, path := range paths {
		if raw, err := os.ReadFile(filepath.Clean(path)); err == nil {
			body, _, _ := strings.Cut(unwrap(string(raw)), "+") // a theme switch adds to it
			now[strings.TrimRight(body, "\n")] = true
		}
	}
	for rel, body := range edits {
		if body, _, _ = strings.Cut(body, "+"); !now[body] {
			r.t.Errorf("%s: the user's %q in %s is gone", r.log, body, rel)
		}
	}
}

// savedEdits are the copies removals made, which may be the only ones.
func (r *orderRun) savedEdits() map[string]string {
	out := make(map[string]string)
	state := filepath.Join(r.home, ".local", "state", "kaiki")
	if _, err := os.Stat(state); err != nil {
		return out
	}
	for _, rel := range homeFiles(r.t, state) {
		if strings.HasPrefix(rel, "packs/") && strings.Contains(rel, "/saved/") {
			body := unwrap(readStr(r.t, filepath.Join(state, rel)))
			if strings.Contains(body, "KaikiDE Waybar") {
				continue // a starter file, which a deploy between two halves of an apply put there
			}
			out[rel] = body
		}
	}
	return out
}

// putNew has the user write a file of their own where a removal took one away.
func (r *orderRun) putNew() {
	for _, name := range []string{"a.lua", "b.lua", "c.lua", "shared.lua"} {
		path := filepath.Join(r.cfg, "hypr", "user.d", name)
		if _, err := os.Lstat(path); err != nil && len(r.removals) > 0 {
			r.write(path)
			r.log += ", new " + name
			return
		}
	}
}

// spoil makes a file of the pack unreadable. The returned function checks that
// it was left alone and gives the user a readable file there again.
func (r *orderRun) spoil(name string) func() {
	files := mustReceipt(r.t, r.cfg, name).Files
	if len(files) == 0 {
		return func() {}
	}
	path := files[r.rng.IntN(len(files))].Standing()
	if _, err := os.Stat(path); err != nil {
		return func() {}
	}
	r.log += ", spoil " + filepath.Base(path)
	r.spoiled[strings.TrimSuffix(path, ".off")] = true
	r.giveUp(path)
	check := func(err error) {
		if err != nil {
			r.t.Fatalf("%s: %v", r.log, err)
		}
	}
	if r.rng.IntN(2) == 0 {
		check(os.Remove(path))
		check(os.Mkdir(path, 0o700))
	} else {
		check(os.Chmod(path, 0))
	}
	was, err := os.Lstat(path)
	check(err)
	return func() {
		now, err := os.Lstat(path)
		if err != nil || now.Mode() != was.Mode() {
			r.t.Errorf("%s: the unreadable %s was touched: %v", r.log, path, err)
		}
		check(os.RemoveAll(path))
		r.write(path)
	}
}

func (r *orderRun) guard() *writeguard.Guard {
	return writeguard.New(filepath.Join(r.home, ".local", "state", "kaiki", "written.json"), []string{filepath.Join(r.cfg, "kaiki")})
}

// themeSwitch rewrites the settings that follow the theme, and one target.
func (r *orderRun) themeSwitch() {
	n := r.rng.IntN(100)
	r.log += ", switch"
	for _, name := range []string{"anim.json", "overlay.json"} {
		path := filepath.Join(r.cfg, "kaiki", name)
		known := r.guard().Recorded(path)
		if err := r.guard().Carry(path, func() error {
			raw, _ := os.ReadFile(filepath.Clean(path))
			base, _, _ := strings.Cut(string(raw), "+")
			if pack, _, _ := strings.Cut(base, " "); !known && slices.Contains([]string{"one", "two", "three"}, pack) {
				// From KaikiDE 0.4, which did not record it: nothing tells the
				// result from an edit, so it has to be treated as one.
				base = "edit " + base
			}
			return atomicfile.Write(path, fmt.Appendf(nil, "%s+%d", base, n), 0o600)
		}); err != nil {
			r.t.Fatal(err)
		}
	}
	if r.legacy {
		forgetSettings(r.t, r.home)
	}
	if err := r.guard().Write(filepath.Join(r.cfg, "kitty", "theme.conf"), fmt.Appendf(nil, "theme %d", n), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *orderRun) edit() {
	rel := []string{"hypr/user.lua", "hypr/user.d/a.lua", "kaiki/anim.json", "waybar/style.css", "nvim/init.lua", "hypr/user.d/a.lua", "hypr/user.d/b.lua", "hypr/user.d/c.lua", "hypr/user.d/shared.lua"}[r.rng.IntN(9)]
	path := filepath.Join(r.cfg, filepath.FromSlash(rel))
	if _, err := os.Stat(path); err == nil {
		r.write(path)
		r.log += ", edit " + rel
	}
}

// editOneOf edits a file the pack owns, which is what a removal must respect.
func (r *orderRun) editOneOf(name string) {
	files := mustReceipt(r.t, r.cfg, name).Files
	if len(files) == 0 {
		return
	}
	path := files[r.rng.IntN(len(files))].Standing()
	if _, err := os.Stat(path); err == nil {
		r.write(path)
		r.log += ", edit " + filepath.Base(path)
	}
}

func (r *orderRun) contents() map[string]string {
	out := make(map[string]string)
	for _, rel := range homeFiles(r.t, r.home) {
		if strings.Contains(rel, writeguard.BackupSuffix) {
			continue
		}
		if raw, err := os.ReadFile(filepath.Clean(filepath.Join(r.home, rel))); err == nil {
			out[rel] = unwrap(string(raw))
		}
	}
	return out
}

func (r *orderRun) edits() map[string]string {
	all := r.contents()
	maps.DeleteFunc(all, func(_, body string) bool { return !strings.HasPrefix(body, "edit ") })
	return all
}

func (r *orderRun) allEdits() map[string]string {
	all := r.edits()
	maps.Copy(all, r.savedEdits())
	return all
}

// isPrior reports what a pack has a copy of: with the pack back in place after a
// rollback, its file is there and the user's is the one it replaced.
func (r *orderRun) isPrior(rel, body string) bool {
	receipts, _, err := packReceipts(r.cfg).List()
	if err != nil {
		r.t.Fatal(err)
	}
	return slices.ContainsFunc(receipts, func(rec receipt.Receipt) bool {
		return slices.ContainsFunc(rec.Files, func(f receipt.File) bool {
			return f.Path == filepath.Join(r.home, rel) && f.Prior != nil && f.Prior.SHA256 == shaOf(wrap(rel, body))
		})
	})
}

func (r *orderRun) assertEditsStay(edits map[string]string) {
	r.t.Helper()
	now := r.contents()
	for rel, body := range edits {
		// Switched off or on by the rollback, a file goes with its edit.
		other, isOff := strings.CutSuffix(rel, ".off")
		if !isOff {
			other = rel + ".off"
		}
		if now[rel] != body && now[other] != body && !r.isPrior(rel, body) {
			r.t.Errorf("%s: the user's %q in %s became %q", r.log, body, rel, now[rel])
		}
	}
}

// assertReceiptsTrue checks what every receipt claims against the disk: its
// files are there as the pack wrote them, or changed by a known hand (a theme
// switch over the user's own file makes "mine+<n>", over none "+<n>"), each has
// one owner, and what a pack replaced is there and never its own.
func (r *orderRun) assertReceiptsTrue() {
	t, store := r.t, packReceipts(r.cfg)
	t.Helper()
	r.assertNoEditLost()
	receipts, broken, err := store.List()
	if err != nil || len(broken) != 0 {
		t.Fatalf("%s: List: %v %v", r.log, broken, err)
	}
	guard := r.guard()
	owner := make(map[string]string)
	settled := true
	for _, rec := range receipts {
		settled = settled && rec.Status == "installed" && rec.Switching == ""
		for _, f := range rec.Files {
			if rec.Removing != "" || rec.Switching != "" || rec.Status == "pending" {
				continue // half of it may be another pack's again, or not moved yet
			}
			path := f.Standing()
			if (path != f.Path) == rec.Enabled && !r.renamed[f.Path] && !r.spoiled[f.Path] && strings.Contains(path, "user.d") {
				t.Errorf("%s: %s is enabled: %v, and its file is %s", r.log, rec.Name, rec.Enabled, path)
			}
			if _, err := os.Stat(path); err != nil && r.renamed[f.Path] {
				f.Off = !f.Off
				path = f.Standing()
			}
			if first := owner[f.Path]; first != "" {
				t.Errorf("%s: %s belongs to %s and %s", r.log, f.Path, first, rec.Name)
			}
			owner[f.Path] = rec.Name
			if _, err := os.Stat(path); err != nil {
				// What could not be read was not put back either.
				if !r.spoiled[f.Path] {
					t.Errorf("%s: %s, which %s owns, is gone", r.log, path, rec.Name)
				}
				continue
			}
			raw := readStr(t, path)
			body := unwrap(raw)
			if !strings.HasPrefix(body, rec.Name+" ") && !strings.HasPrefix(body, "edit ") && !strings.HasPrefix(strings.TrimPrefix(body, "mine"), "+") && !guard.Recorded(path) {
				t.Errorf("%s: %s, which %s owns, holds %q", r.log, f.Path, rec.Name, body)
			}
			if strings.HasPrefix(body, rec.Name+" ") && !strings.Contains(body, "+") && !f.Wrote(shaOf(raw)) {
				t.Errorf("%s: %s holds %q, which is not the version %s has a record of", r.log, path, body, rec.Name)
			}
			if f.Prior == nil {
				continue
			}
			prior, err := store.ReadPrior(rec.Name, *f.Prior)
			if errors.Is(err, fs.ErrNotExist) && len(r.spoiled) > 0 {
				// Every file of these packs has one of three contents, so the copy a
				// removal leaves for a file it cannot read is also that of another
				// file, and goes when a rollback has put that one back.
				continue
			}
			if err != nil {
				t.Errorf("%s: what %s replaced at %s: %v", r.log, rec.Name, f.Path, err)
			}
			// KaikiDE 0.4 left no record: a file that the first recorded version
			// lacks and a later one has again looks like one from before the pack.
			// The same goes for a file taken from a pack that never got to write it
			// over this one's, which was removed meanwhile.
			if r.recorded && f.TakenFrom == nil && strings.HasPrefix(string(prior), rec.Name+" ") {
				t.Errorf("%s: %s took its own %q in %s for what it replaced", r.log, rec.Name, prior, f.Path)
			}
		}
	}
	if settled {
		r.assertPluginsAgree(receipts)
	}
	if settled && r.recorded && len(r.renamed) == 0 {
		r.assertNothingStale(owner)
	}
}

// assertNothingStale finds files of a pack that no receipt names. A config
// directory that a removal kept whole is the user's by then.
func (r *orderRun) assertNothingStale(owner map[string]string) {
	r.t.Helper()
	for rel, body := range r.contents() {
		pack, _, _ := strings.Cut(body, " ")
		if !slices.Contains([]string{"one", "two", "three"}, pack) || strings.Contains(rel, "nvim/") || strings.Contains(rel, "kitty/") || strings.Contains(rel, ".kaiki-tmp-") {
			continue
		}
		if got := owner[filepath.Join(r.home, strings.TrimSuffix(rel, ".off"))]; got != pack {
			r.t.Errorf("%s: %s holds %q and belongs to %q", r.log, rel, body, got)
		}
	}
}

func shaOf(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// Applies from any folder, take-overs, deploys, theme switches, edits and
// rollbacks of any snapshot, the first of them by KaikiDE 0.4, never leave a
// receipt that says something false and never lose an edit. Undoing everything
// leaves nothing of a pack.
func TestReceiptsStayTrueInAnyOrder(t *testing.T) {
	t.Parallel()
	for seed := range uint64(40) {
		r := newOrderRun(t, seed)
		mustWriteFile(t, filepath.Join(r.cfg, "hypr", "user.lua"), "mine")
		mustWriteFile(t, filepath.Join(r.cfg, "kaiki", "anim.json"), "mine")
		steps := []func(){r.apply, r.apply, r.apply, r.deploy, r.rollback, r.rollback, r.themeSwitch, r.edit, r.edit, r.remove, r.remove, r.putNew, r.toggle, r.toggle, r.toggle, r.rename, r.leftover, r.editOff, r.rollbackTwice}
		for step := range 14 {
			r.legacy = !r.recorded && step < 5
			steps[r.rng.IntN(len(steps))]()
			r.assertReceiptsTrue()
			if t.Failed() {
				return
			}
		}
		r.undoEverything()
		if t.Failed() {
			return
		}
	}
}

func newOrderRun(t *testing.T, seed uint64) *orderRun {
	t.Helper()
	svc, home := uninstallHome(t, "")
	return &orderRun{
		t: t, svc: svc, home: home, cfg: filepath.Join(home, ".config"), log: fmt.Sprintf("seed %d", seed), deploys: map[string]bool{}, recorded: seed%2 == 1, editBeforeRemove: true, ever: map[string]bool{}, renamed: map[string]bool{}, spoiled: map[string]bool{},
		rng: rand.New(rand.NewPCG(seed, 1)), //nolint:gosec // G404: a repeatable test sequence, not a secret
	}
}

// undoEverything ends a sequence with a rollback of all runs.
func (r *orderRun) undoEverything() {
	r.t.Helper()
	edits, all := r.edits(), r.allEdits()
	if len(r.ids) > 0 {
		rollbackAll(r.t, r.svc, false)
	}
	r.log += ", rollback all"
	r.assertEditsStay(edits)
	r.assertEditsSomewhere(all)
	for rel, body := range r.contents() {
		if strings.Contains(rel, ".kaiki-tmp-") || (!r.recorded && len(r.renamed) > 0 && strings.HasSuffix(rel, ".off")) {
			continue // no record tells of the file, so nobody may delete it
		}
		if strings.HasPrefix(body, "one ") || strings.HasPrefix(body, "two ") || strings.HasPrefix(body, "three ") {
			r.t.Errorf("%s: %s still holds %q", r.log, rel, body)
		}
	}
	if packs, err := r.svc.InstalledPacks(); err != nil || len(packs) != 0 {
		r.t.Errorf("%s: receipts left = %+v (%v)", r.log, packs, err)
	}
}

// handOverDisabled begins with one pack disabled, and the other, which has taken
// its files over, too.
func (r *orderRun) handOverDisabled() {
	for _, name := range []string{"one", "two"} {
		r.applyOnce(name, deploy.PackOptions{Path: v2Pack(r.t, name, r.packFiles(name)), TakeOver: true}, "")
		r.ids = append(r.ids, switchPack(r.t, r.svc, name, false).SnapshotID)
		r.log += ", disable " + name
	}
}

// Two packs share a Hyprland file, a plugin and a font, and hand them to each
// other while either may be disabled. The sequences above rarely come to an apply
// that fails halfway in such a state.
func TestTakeOversOfDisabledPacks(t *testing.T) {
	t.Parallel()
	for seed := range uint64(60) {
		r := newOrderRun(t, seed)
		r.recorded, r.sharing = true, true
		if seed%2 == 1 {
			r.handOverDisabled()
		}
		steps := []func(){r.apply, r.apply, r.apply, r.apply, r.toggle, r.toggle, r.toggle, r.editOff, r.rename, r.rollbackTwice, r.remove}
		for range 14 {
			steps[r.rng.IntN(len(steps))]()
			r.assertReceiptsTrue()
			if t.Failed() {
				return
			}
		}
		r.undoEverything()
		if t.Failed() {
			return
		}
	}
}
