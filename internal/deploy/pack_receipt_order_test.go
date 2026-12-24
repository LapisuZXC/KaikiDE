package deploy_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// assertReceiptsTrue checks what every receipt claims against the disk: its
// files are there as written, each has one owner and every saved copy exists.
func assertReceiptsTrue(t *testing.T, cfg, after string) {
	t.Helper()
	store := packReceipts(cfg)
	receipts, broken, err := store.List()
	if err != nil || len(broken) != 0 {
		t.Fatalf("%s: List: %v %v", after, broken, err)
	}
	owner := make(map[string]string)
	for _, r := range receipts {
		if r.Status != "installed" {
			t.Errorf("%s: %s is %s", after, r.Name, r.Status)
		}
		for _, f := range r.Files {
			if first := owner[f.Path]; first != "" {
				t.Errorf("%s: %s belongs to %s and %s", after, f.Path, first, r.Name)
			}
			owner[f.Path] = r.Name
			raw, err := os.ReadFile(f.Path)
			if sum := sha256.Sum256(raw); err != nil || hex.EncodeToString(sum[:]) != f.SHA256 {
				t.Errorf("%s: %s does not hold what the receipt of %s says (%v)", after, f.Path, r.Name, err)
			}
			if f.Prior == nil {
				continue
			}
			if _, err := os.Stat(store.PriorPath(r.Name, *f.Prior)); err != nil {
				t.Errorf("%s: the copy %s replaced is gone: %v", after, r.Name, err)
			}
		}
	}
}

// Applies, take-overs, deploys and rollbacks of any snapshot, in any order,
// never leave a receipt that says something false, and undoing everything
// brings the original home back.
func TestReceiptsStayTrueInAnyOrder(t *testing.T) {
	t.Parallel()
	for seed := range uint64(25) {
		rng := rand.New(rand.NewPCG(seed, 1)) //nolint:gosec // G404: a repeatable test sequence, not a secret
		svc, home := uninstallHome(t, "")
		cfg := filepath.Join(home, ".config")
		mustWriteFile(t, filepath.Join(cfg, "hypr", "user.lua"), "-- mine\n")
		mustWriteFile(t, filepath.Join(cfg, "kaiki", "anim.json"), `{"mine": true}`)
		rels := []string{"wm/hypr/user.lua", "wm/anim.json", "wm/waybar/style.css", "wm/hypr/user.d/a.lua", "wm/hypr/user.d/b.lua", "config/nvim/init.lua"}
		var ids []string
		log := fmt.Sprintf("seed %d", seed)
		for range 10 {
			switch rng.IntN(5) {
			case 0:
				rep, err := svc.Apply(t.Context(), deploy.ApplyOptions{SkipSystemd: true})
				if err != nil {
					t.Fatal(err)
				}
				ids = append(ids, rep.SnapshotID)
				log += ", deploy"
			case 1:
				if len(ids) == 0 {
					continue
				}
				i := rng.IntN(len(ids))
				_, err := svc.Rollback(t.Context(), deploy.RollbackOptions{SnapshotID: ids[i]})
				log += fmt.Sprintf(", rollback %d (%v)", i, err != nil)
				if err == nil {
					ids = slices.Delete(ids, i, i+1)
				} else if !errors.Is(err, deploy.ErrLaterRun) {
					t.Fatalf("%s: %v", log, err)
				}
			default:
				name := []string{"one", "two", "three"}[rng.IntN(3)]
				files := map[string]string{"packages/pkg_user.lst": name + "\n"}
				for _, rel := range rels {
					if rng.IntN(2) == 0 {
						files[rel] = fmt.Sprintf("%s %d\n", name, rng.IntN(3))
					}
				}
				rep, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: v2Pack(t, name, files), TakeOver: rng.IntN(2) == 0})
				log += fmt.Sprintf(", apply %s (%v)", name, err != nil)
				if err == nil {
					ids = append(ids, rep.SnapshotID)
				} else if !errors.Is(err, deploy.ErrPathOwned) {
					t.Fatalf("%s: %v", log, err)
				}
			}
			assertReceiptsTrue(t, cfg, log)
		}
		if len(ids) > 0 {
			rollbackAll(t, svc, false)
		}
		if got := readStr(t, filepath.Join(cfg, "hypr", "user.lua")) + readStr(t, filepath.Join(cfg, "kaiki", "anim.json")); got != "-- mine\n"+`{"mine": true}` {
			t.Errorf("%s: the user's files = %q", log, got)
		}
		if packs, err := svc.InstalledPacks(); err != nil || len(packs) != 0 {
			t.Errorf("%s: receipts left = %+v (%v)", log, packs, err)
		}
		assertMissing(t, filepath.Join(cfg, "nvim"))
		if t.Failed() {
			return
		}
	}
}
