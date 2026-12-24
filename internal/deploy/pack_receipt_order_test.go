package deploy_test

import (
	"errors"
	"fmt"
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
}

func (r *orderRun) packFiles(name string) map[string]string {
	files := map[string][]string{
		"one":   {"wm/hypr/user.lua", "wm/hypr/user.d/a.lua", "wm/anim.json", "config/nvim/init.lua"},
		"two":   {"wm/waybar/style.css", "wm/hypr/user.d/b.lua", "wm/anim.json", "wm/overlay.json", "config/kitty/theme.conf"},
		"three": {"wm/hypr/user.lua", "wm/waybar/style.css", "wm/hypr/user.d/c.lua", "wm/desktop.json", "wm/ui.json"},
	}[name]
	dropped := r.rng.IntN(2 * len(files))
	out := map[string]string{"packages/pkg_user.lst": name + "\n"}
	for i, rel := range files {
		if i != dropped {
			out[rel] = fmt.Sprintf("%s %d", name, r.rng.IntN(3))
		}
	}
	return out
}

func (r *orderRun) apply() {
	name := []string{"one", "two", "three"}[r.rng.IntN(3)]
	folder := name + []string{"", "-main", "-0.2"}[r.rng.IntN(3)]
	pack := v2Pack(r.t, folder, r.packFiles(name))
	mustWriteFile(r.t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "`+name+`"}`)
	rep, err := r.svc.ApplyPack(r.t.Context(), deploy.PackOptions{Path: pack, TakeOver: r.legacy || r.rng.IntN(2) == 0})
	r.log += fmt.Sprintf(", apply %s (%v)", folder, err != nil)
	if errors.Is(err, deploy.ErrPathOwned) || errors.Is(err, deploy.ErrRemovalPending) {
		return
	}
	if err != nil {
		r.t.Fatalf("%s: %v", r.log, err)
	}
	r.ids = append(r.ids, rep.SnapshotID)
	if r.legacy {
		makeLegacy(r.t, r.svc, r.home, rep.SnapshotID)
	} else if r.rng.IntN(2) == 0 { // the other half was killed before this
		if err := r.svc.RecordWritten(rep.SnapshotID); err != nil {
			r.t.Fatal(err)
		}
	}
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
	edits := r.edits()
	i := len(r.ids) - 1 - r.rng.IntN(min(3, len(r.ids)))
	id := r.ids[i]
	_, err := r.svc.Rollback(r.t.Context(), deploy.RollbackOptions{SnapshotID: id})
	r.log += fmt.Sprintf(", rollback %d of %d (%v)", i+1, len(r.ids), err != nil)
	if err == nil {
		r.ids = slices.Delete(r.ids, i, i+1)
	} else if !errors.Is(err, deploy.ErrLaterRun) {
		r.t.Fatalf("%s: %v", r.log, err)
	}
	switch {
	case slices.Contains(r.removals, id):
		// What the removal had put back is again what the pack replaced.
		r.assertEditsSomewhere(edits)
	case !r.deploys[id]:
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
	}
	stage, edits := removeStages()[r.rng.IntN(len(removeStages()))], r.edits()
	r.svc.BeforeStage(failAt(stage))
	rep, err := r.svc.RemovePack(r.t.Context(), deploy.RemoveOptions{Name: name})
	r.svc.BeforeStage(nil)
	r.log += fmt.Sprintf(", remove %s, cut at %q", name, stage)
	if errors.Is(err, deploy.ErrPackNotInstalled) {
		return
	}
	if rep.SnapshotID != "" && !slices.Contains(r.ids, rep.SnapshotID) { // a resumed run has none of its own
		r.ids, r.removals = append(r.ids, rep.SnapshotID), append(r.removals, rep.SnapshotID)
	}
	if err != nil && r.rng.IntN(3) > 0 { // else it stays cut short
		again, err := r.svc.RemovePack(r.t.Context(), deploy.RemoveOptions{Name: name})
		if err != nil && !errors.Is(err, deploy.ErrPackNotInstalled) {
			r.t.Fatalf("%s: %v", r.log, err)
		}
		if again.SnapshotID != "" && again.SnapshotID != rep.SnapshotID {
			r.ids, r.removals = append(r.ids, again.SnapshotID), append(r.removals, again.SnapshotID)
		}
		r.log += ", again"
	}
	r.assertEditsSomewhere(edits)
}

// assertEditsSomewhere allows for an edited file that a removal moved to the
// saved ones, or that is what a pack replaced.
func (r *orderRun) assertEditsSomewhere(edits map[string]string) {
	r.t.Helper()
	now := slices.Collect(maps.Values(r.contents()))
	kept, err := filepath.Glob(filepath.Join(r.home, ".local", "state", "kaiki", "packs", "*", "*", "*"))
	saved, savedErr := filepath.Glob(filepath.Join(r.home, ".local", "state", "kaiki", "packs", "*", "saved", "*", "*"))
	if err != nil || savedErr != nil {
		r.t.Fatal(err, savedErr)
	}
	for _, path := range append(kept, saved...) {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			now = append(now, readStr(r.t, path))
		}
	}
	for rel, body := range edits {
		if !slices.Contains(now, body) {
			r.t.Errorf("%s: the user's %q in %s is gone", r.log, body, rel)
		}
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
	rel := []string{"hypr/user.lua", "hypr/user.d/a.lua", "kaiki/anim.json", "waybar/style.css", "nvim/init.lua", "hypr/user.d/a.lua", "hypr/user.d/b.lua", "hypr/user.d/c.lua"}[r.rng.IntN(8)]
	path := filepath.Join(r.cfg, filepath.FromSlash(rel))
	if _, err := os.Stat(path); err == nil {
		mustWriteFile(r.t, path, fmt.Sprintf("edit %d", r.rng.IntN(100)))
		r.log += ", edit " + rel
	}
}

// editOneOf edits a file the pack owns, which is what a removal must respect.
func (r *orderRun) editOneOf(name string) {
	files := mustReceipt(r.t, r.cfg, name).Files
	if len(files) == 0 {
		return
	}
	path := files[r.rng.IntN(len(files))].Path
	if _, err := os.Stat(path); err == nil {
		mustWriteFile(r.t, path, fmt.Sprintf("edit %d", r.rng.IntN(100)))
		r.log += ", edit " + filepath.Base(path)
	}
}

func (r *orderRun) contents() map[string]string {
	out := make(map[string]string)
	for _, rel := range homeFiles(r.t, r.home) {
		if !strings.Contains(rel, writeguard.BackupSuffix) {
			out[rel] = readStr(r.t, filepath.Join(r.home, rel))
		}
	}
	return out
}

func (r *orderRun) edits() map[string]string {
	all := r.contents()
	maps.DeleteFunc(all, func(_, body string) bool { return !strings.HasPrefix(body, "edit ") })
	return all
}

func (r *orderRun) assertEditsStay(edits map[string]string) {
	r.t.Helper()
	now := r.contents()
	for rel, body := range edits {
		if now[rel] != body {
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
	receipts, broken, err := store.List()
	if err != nil || len(broken) != 0 {
		t.Fatalf("%s: List: %v %v", r.log, broken, err)
	}
	guard := r.guard()
	owner := make(map[string]string)
	for _, rec := range receipts {
		if rec.Status != "installed" && rec.Removing == "" {
			t.Errorf("%s: %s is %s", r.log, rec.Name, rec.Status)
		}
		for _, f := range rec.Files {
			if rec.Removing != "" {
				continue // half of it may be another pack's again
			}
			if first := owner[f.Path]; first != "" {
				t.Errorf("%s: %s belongs to %s and %s", r.log, f.Path, first, rec.Name)
			}
			owner[f.Path] = rec.Name
			if _, err := os.Stat(f.Path); err != nil {
				t.Errorf("%s: %s, which %s owns, is gone", r.log, f.Path, rec.Name)
				continue
			}
			body := readStr(t, f.Path)
			if !strings.HasPrefix(body, rec.Name+" ") && !strings.HasPrefix(body, "edit ") && !strings.HasPrefix(strings.TrimPrefix(body, "mine"), "+") && !guard.Recorded(f.Path) {
				t.Errorf("%s: %s, which %s owns, holds %q", r.log, f.Path, rec.Name, body)
			}
			if f.Prior == nil {
				continue
			}
			if prior := readStr(t, store.PriorPath(rec.Name, *f.Prior)); strings.HasPrefix(prior, rec.Name+" ") {
				t.Errorf("%s: %s took its own %q in %s for what it replaced", r.log, rec.Name, prior, f.Path)
			}
		}
	}
}

// Applies from any folder, take-overs, deploys, theme switches, edits and
// rollbacks of any snapshot, the first of them by KaikiDE 0.4, never leave a
// receipt that says something false and never lose an edit. Undoing everything
// leaves nothing of a pack.
func TestReceiptsStayTrueInAnyOrder(t *testing.T) {
	t.Parallel()
	for seed := range uint64(40) {
		svc, home := uninstallHome(t, "")
		r := &orderRun{
			t: t, svc: svc, home: home, cfg: filepath.Join(home, ".config"), log: fmt.Sprintf("seed %d", seed), deploys: map[string]bool{}, editBeforeRemove: true,
			rng: rand.New(rand.NewPCG(seed, 1)), //nolint:gosec // G404: a repeatable test sequence, not a secret
		}
		mustWriteFile(t, filepath.Join(r.cfg, "hypr", "user.lua"), "mine")
		mustWriteFile(t, filepath.Join(r.cfg, "kaiki", "anim.json"), "mine")
		steps := []func(){r.apply, r.apply, r.apply, r.deploy, r.rollback, r.rollback, r.themeSwitch, r.edit, r.edit, r.remove, r.remove}
		for step := range 14 {
			r.legacy = seed%2 == 0 && step < 5
			steps[r.rng.IntN(len(steps))]()
			r.assertReceiptsTrue()
		}
		edits := r.edits()
		if len(r.ids) > 0 {
			rollbackAll(t, svc, false)
		}
		r.log += ", rollback all"
		r.assertEditsStay(edits)
		for rel, body := range r.contents() {
			if strings.HasPrefix(body, "one ") || strings.HasPrefix(body, "two ") || strings.HasPrefix(body, "three ") {
				t.Errorf("%s: %s still holds %q", r.log, rel, body)
			}
		}
		if packs, err := svc.InstalledPacks(); err != nil || len(packs) != 0 {
			t.Errorf("%s: receipts left = %+v (%v)", r.log, packs, err)
		}
		if t.Failed() {
			return
		}
	}
}
