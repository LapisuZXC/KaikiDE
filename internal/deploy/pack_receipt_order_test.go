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
	log     string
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
	if errors.Is(err, deploy.ErrPathOwned) {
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
	// Undoing one deploy apply restores its files whatever they hold by now.
	if !r.deploys[id] {
		r.assertEditsStay(edits)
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
	rel := []string{"hypr/user.lua", "hypr/user.d/a.lua", "kaiki/anim.json", "waybar/style.css", "nvim/init.lua"}[r.rng.IntN(5)]
	path := filepath.Join(r.cfg, filepath.FromSlash(rel))
	if _, err := os.Stat(path); err == nil {
		mustWriteFile(r.t, path, fmt.Sprintf("edit %d", r.rng.IntN(100)))
		r.log += ", edit " + rel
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
// files are there as the pack wrote them, or changed by a known hand, each has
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
		if rec.Status != "installed" {
			t.Errorf("%s: %s is %s", r.log, rec.Name, rec.Status)
		}
		for _, f := range rec.Files {
			if first := owner[f.Path]; first != "" {
				t.Errorf("%s: %s belongs to %s and %s", r.log, f.Path, first, rec.Name)
			}
			owner[f.Path] = rec.Name
			body := readStr(t, f.Path)
			if !strings.HasPrefix(body, rec.Name+" ") && !strings.HasPrefix(body, "edit ") && !guard.Recorded(f.Path) {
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
			t: t, svc: svc, home: home, cfg: filepath.Join(home, ".config"), log: fmt.Sprintf("seed %d", seed), deploys: map[string]bool{},
			rng: rand.New(rand.NewPCG(seed, 1)), //nolint:gosec // G404: a repeatable test sequence, not a secret
		}
		mustWriteFile(t, filepath.Join(r.cfg, "hypr", "user.lua"), "mine")
		mustWriteFile(t, filepath.Join(r.cfg, "kaiki", "anim.json"), "mine")
		steps := []func(){r.apply, r.apply, r.apply, r.deploy, r.rollback, r.rollback, r.themeSwitch, r.edit}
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
