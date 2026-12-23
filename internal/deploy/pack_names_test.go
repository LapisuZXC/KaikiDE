package deploy_test

import (
	"archive/tar"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestPackRefusesControlCharactersInEveryModule(t *testing.T) {
	t.Parallel()
	for _, rel := range []string{
		"themes/c\rApplied.json",
		"themes/wallpapers/kage/a\x1b[8m.png",
		"themes/wallpapers/k\x1b[2Jage/a.png",
		"themes/emblems/e\n.png",
		"themes/logos/l\x07.png",
		"themes/fonts/f\x7f.ttf",
		"themes/cursors/c\t/index.theme",
		"wallpapers/kage/a\x1b.png",
		"apps/templates/b\x1b[2J.tmpl",
		"templates/b\u009b2J.tmpl",
		"wm/hypr/user.d/a\x1b.lua",
		"config/nvim/a\x1b.lua",
		"plugins/p/a\x1b",
		"notes\x1b.txt",
	} {
		t.Run(strings.ToValidUTF8(filepath.Dir(rel), "?"), func(t *testing.T) {
			t.Parallel()
			svc, home := newPlanService(t)
			pack := filepath.Join(t.TempDir(), "packs", "p")
			mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "p"}`)
			mustWriteFile(t, filepath.Join(pack, filepath.FromSlash(rel)), "x")
			archive := filepath.Join(t.TempDir(), "p.tar.gz")
			writeCustomTarGz(t, archive, []tarSpec{
				{name: "pack.json", body: `{"version": 2, "name": "p"}`, typ: tar.TypeReg},
				{name: rel, body: "x", typ: tar.TypeReg},
			})
			for _, path := range []string{pack, archive} {
				rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: path, DryRun: true})
				if !errors.Is(err, deploy.ErrInvalidPack) || !strings.Contains(err.Error(), "control character") {
					t.Fatalf("%q in %s: err = %v, want ErrInvalidPack about a control character", rel, filepath.Base(path), err)
				}
				if strings.ContainsAny(err.Error(), "\x1b\r\n\t\x07\x7f\u009b") {
					t.Errorf("the error prints the name raw: %q", err)
				}
				if len(rep.Actions) != 0 {
					t.Errorf("a refused pack has a plan: %+v", rep.Actions)
				}
			}
			listing, err := deploy.ListPacks(filepath.Dir(filepath.Dir(pack)))
			if err != nil || len(listing.Packs) != 1 || !strings.Contains(listing.Packs[0].Error, "control character") {
				t.Errorf("ListPacks = (%+v, %v), want the pack listed as one that cannot be applied", listing, err)
			}
			if _, err := os.Stat(filepath.Join(home, ".config")); !os.IsNotExist(err) {
				t.Errorf("a refused pack wrote into the config dir: %v", err)
			}
		})
	}
}
