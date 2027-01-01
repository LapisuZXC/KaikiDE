package deploy_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func TestPackExportAndApplyDirectoryRoundTrip(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	srcHome := filepath.Join(tmp, "src-home")
	srcCfg := filepath.Join(srcHome, ".config")
	srcData := filepath.Join(srcHome, ".local", "share", "kaiki")
	srcShare := filepath.Join(srcHome, ".local", "share")

	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "themes", "yomi.json"), `{"id":"yomi","cursor":"yomi-cur"}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "fonts.json"), `{"overrides":{"yomi":{"ui":"Inter"}}}`+"\n")
	mustWriteFile(t, filepath.Join(srcData, "wallpapers", "yomi", "moon.jpg"), "moon-jpg")
	mustWriteFile(t, filepath.Join(srcData, "emblems", "rune.svg"), "<svg/>")
	mustWriteFile(t, filepath.Join(srcData, "logos", "cat.png"), "cat-png")
	mustWriteFile(t, filepath.Join(srcShare, "fonts", "kaiki", "custom.ttf"), "ttf-bytes")
	mustWriteFile(t, filepath.Join(srcShare, "icons", "yomi-cur", "index.theme"), "[Icon Theme]\nName=yomi-cur\n")
	mustWriteFile(t, filepath.Join(srcShare, "icons", "yomi-cur", "cursors", "left_ptr"), "xcur")
	mustWriteFile(t, filepath.Join(srcShare, "icons", "unrelated-cur", "cursors", "left_ptr"), "skip-me")
	mustWriteFile(t, filepath.Join(srcCfg, "hypr", "user.lua"), "hl.env(\"EDITOR\", \"nvim\")\n")
	mustWriteFile(t, filepath.Join(srcCfg, "waybar", "config.jsonc"), `{"height":32}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "waybar", "style.css"), "* { font-size: 12px; }\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "anim.json"), `{"engine":"hyprimate"}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "overlay.json"), `{"clock":{"enabled":true}}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "notifications.json"), `{"layout":"stacks"}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "sounds.json"), `{"volume":40}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "ui.json"), `{"themes":{"yomi":{"radius":8,"cursor":"ui-cur"}}}`+"\n")
	mustWriteFile(t, filepath.Join(srcShare, "icons", "ui-cur", "cursors", "left_ptr"), "ui-xcur")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "theme.json"), `{"default_theme":"yomi"}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "hypr", "hypridle.conf"), "general {}\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "desktop.json"), `{"idle":{"lock":600},"osd":{"volume_step":2}}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "launcher.json"), `{"first":["kitty"]}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "templates", "kitty.conf.tmpl"), "# {{ .ID }}\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "targets.json"), `{"targets":[{"name":"custom"}]}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "pkg_user.lst"), "ripgrep\nfd\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "local.json"), `{"monitors":["DP-1"],"vault":"~/private-notes"}`+"\n")

	srcSvc := deploy.New(deploy.Deps{
		HomeDir:   srcHome,
		ConfigDir: srcCfg,
		DataDir:   srcData,
	})

	exportDir := filepath.Join(tmp, "exported-pack")
	expRep, err := srcSvc.ExportPack(context.Background(), deploy.PackExportOptions{
		Output:      exportDir,
		Name:        "paranormal-rice",
		Description: "Portable test pack",
	})
	if err != nil {
		t.Fatalf("ExportPack failed: %v", err)
	}
	if expRep.Archive || expRep.Name != "paranormal-rice" || len(expRep.Modules) != 4 {
		t.Fatalf("unexpected PackExportReport: %+v", expRep)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "local.json")); !os.IsNotExist(err) {
		t.Errorf("local.json leaked into exported pack directory")
	}
	if _, err := os.Stat(filepath.Join(exportDir, "themes", "cursors", "unrelated-cur")); !os.IsNotExist(err) {
		t.Errorf("unreferenced cursor theme exported")
	}

	rawManifest := readStr(t, filepath.Join(exportDir, "pack.json"))
	var manifest deploy.PackManifest
	if err := json.Unmarshal([]byte(rawManifest), &manifest); err != nil {
		t.Fatalf("parse exported pack.json: %v", err)
	}
	if manifest.Version != 1 || manifest.Name != "paranormal-rice" {
		t.Errorf("unexpected exported pack.json: %+v", manifest)
	}
	if _, err := os.Stat(filepath.Join(exportDir, "pack.yaml")); !os.IsNotExist(err) {
		t.Errorf("export still writes pack.yaml")
	}

	dstHome := filepath.Join(tmp, "dst-home")
	dstCfg := filepath.Join(dstHome, ".config")
	dstData := filepath.Join(dstHome, ".local", "share", "kaiki")
	dstShare := filepath.Join(dstHome, ".local", "share")
	origLocal := `{"monitors":["eDP-1"],"vault":"~/work-vault"}` + "\n"
	mustWriteFile(t, filepath.Join(dstCfg, "kaiki", "local.json"), origLocal)

	runner := &fakeRunner{}
	dstSvc := deploy.New(deploy.Deps{
		HomeDir:   dstHome,
		ConfigDir: dstCfg,
		DataDir:   dstData,
		Runner:    runner,
		LookPath: func(bin string) (string, error) {
			if bin == "fc-cache" {
				return "/usr/bin/fc-cache", nil
			}
			return "", os.ErrNotExist
		},
	})

	rep, err := dstSvc.ApplyPack(context.Background(), deploy.PackOptions{Path: exportDir})
	if err != nil {
		t.Fatalf("ApplyPack failed: %v", err)
	}
	if rep.PackName != "paranormal-rice" || rep.SnapshotID == "" || len(rep.Modules) != 4 {
		t.Fatalf("unexpected ApplyPack report: %+v", rep)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "local.json")); got != origLocal {
		t.Errorf("destination local.json modified: %q", got)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "sounds.json")); got != `{"volume":40}`+"\n" {
		t.Errorf("sounds.json not applied to the config dir: %q", got)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "overlay.json")); got != `{"clock":{"enabled":true}}`+"\n" {
		t.Errorf("overlay.json not applied to the config dir: %q", got)
	}
	// The idle times and key steps travel as wm/desktop.json.
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "desktop.json")); got != `{"idle":{"lock":600},"osd":{"volume_step":2}}`+"\n" {
		t.Errorf("desktop.json not applied to the config dir: %q", got)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "launcher.json")); got != `{"first":["kitty"]}`+"\n" {
		t.Errorf("launcher.json not applied to the config dir: %q", got)
	}
	// The per-theme look travels as wm/ui.json, and a cursor it selects comes along.
	if got := readStr(t, filepath.Join(exportDir, "wm", "ui.json")); got != `{"themes":{"yomi":{"radius":8,"cursor":"ui-cur"}}}`+"\n" {
		t.Errorf("pack wm/ui.json = %q", got)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "ui.json")); got != `{"themes":{"yomi":{"radius":8,"cursor":"ui-cur"}}}`+"\n" {
		t.Errorf("ui.json not applied to the config dir: %q", got)
	}
	if got := readStr(t, filepath.Join(dstShare, "icons", "ui-cur", "cursors", "left_ptr")); got != "ui-xcur" {
		t.Errorf("the cursor ui.json selects was not applied: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dstShare, "icons", "unrelated-cur")); !os.IsNotExist(err) {
		t.Errorf("a cursor nothing selects was exported")
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "notifications.json")); got != `{"layout":"stacks"}`+"\n" {
		t.Errorf("notifications.json not applied to the config dir: %q", got)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "theme.json")); got != `{"default_theme":"yomi"}`+"\n" {
		t.Errorf("theme.json not applied: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dstCfg, "kaiki", "themes", "theme.json")); !os.IsNotExist(err) {
		t.Errorf("themes/theme.json misclassified as theme definition")
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "fonts.json")); got != `{"overrides":{"yomi":{"ui":"Inter"}}}`+"\n" {
		t.Errorf("fonts.json mismatch: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dstCfg, "kaiki", "themes", "fonts.json")); !os.IsNotExist(err) {
		t.Errorf("themes/fonts.json misclassified as theme definition")
	}
	if got := readStr(t, filepath.Join(dstShare, "fonts", "kaiki", "custom.ttf")); got != "ttf-bytes" {
		t.Errorf("font not applied: %q", got)
	}
	if got := readStr(t, filepath.Join(dstShare, "icons", "yomi-cur", "cursors", "left_ptr")); got != "xcur" {
		t.Errorf("cursor not applied: %q", got)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "targets.json")); got != `{"targets":[{"name":"custom"}]}`+"\n" {
		t.Errorf("targets.json not applied: %q", got)
	}
	if got := readStr(t, filepath.Join(dstData, "logos", "cat.png")); got != "cat-png" {
		t.Errorf("fastfetch logo not applied: %q", got)
	}

	fcCalls := 0
	for _, c := range runner.calls {
		if len(c) >= 2 && c[0] == "fc-cache" && c[1] == "-f" {
			fcCalls++
		}
	}
	if fcCalls != 1 {
		t.Errorf("fc-cache -f calls = %d, want 1", fcCalls)
	}

	if _, err := dstSvc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("Rollback failed: %v", err)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "local.json")); got != origLocal {
		t.Errorf("local.json damaged after rollback: %q", got)
	}
	for _, gone := range []string{
		filepath.Join(dstCfg, "kaiki", "themes", "yomi.json"),
		filepath.Join(dstCfg, "kaiki", "fonts.json"),
		filepath.Join(dstShare, "fonts", "kaiki", "custom.ttf"),
		filepath.Join(dstData, "logos", "cat.png"),
		filepath.Join(dstShare, "icons", "yomi-cur", "cursors", "left_ptr"),
		filepath.Join(dstCfg, "kaiki", "targets.json"),
		filepath.Join(dstCfg, "kaiki", "overlay.json"),
		filepath.Join(dstCfg, "kaiki", "ui.json"),
		filepath.Join(dstCfg, "kaiki", "desktop.json"),
		filepath.Join(dstCfg, "kaiki", "launcher.json"),
		filepath.Join(dstShare, "icons", "ui-cur", "cursors", "left_ptr"),
		filepath.Join(dstCfg, "kaiki", "notifications.json"),
		filepath.Join(dstCfg, "kaiki", "theme.json"),
		filepath.Join(dstCfg, "kaiki", "pkg_user.lst"),
	} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s survived rollback", gone)
		}
	}
}

func TestPackExportAndApplyArchiveAndOnlyFilter(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	srcHome := filepath.Join(tmp, "src")
	srcCfg := filepath.Join(srcHome, ".config")
	srcData := filepath.Join(srcHome, ".local", "share", "kaiki")

	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "themes", "kage.json"), `{"id":"kage"}`+"\n")
	mustWriteFile(t, filepath.Join(srcData, "wallpapers", "kage", "shadow.jpg"), "shadow")
	mustWriteFile(t, filepath.Join(srcCfg, "hypr", "user.lua"), "-- wm lua\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "targets.json"), `{"targets":[]}`+"\n")
	mustWriteFile(t, filepath.Join(srcCfg, "kaiki", "pkg_user.lst"), "ripgrep\nfd\n")

	srcSvc := deploy.New(deploy.Deps{
		HomeDir:   srcHome,
		ConfigDir: srcCfg,
		DataDir:   srcData,
	})

	archivePath := filepath.Join(tmp, "sample.kaiki-pack.tar.gz")
	expRep, err := srcSvc.ExportPack(context.Background(), deploy.PackExportOptions{Output: archivePath})
	if err != nil {
		t.Fatalf("ExportPack archive failed: %v", err)
	}
	if !expRep.Archive || expRep.Name != "sample" {
		t.Fatalf("unexpected archive ExportPack report: %+v", expRep)
	}

	dstHome := filepath.Join(tmp, "dst")
	dstCfg := filepath.Join(dstHome, ".config")
	dstData := filepath.Join(dstHome, ".local", "share", "kaiki")
	mustWriteFile(t, filepath.Join(dstCfg, "kaiki", "pkg_user.lst"), "neovim\n")

	dstSvc := deploy.New(deploy.Deps{
		HomeDir:   dstHome,
		ConfigDir: dstCfg,
		DataDir:   dstData,
	})

	dryRep, err := dstSvc.ApplyPack(context.Background(), deploy.PackOptions{
		Path:    archivePath,
		DryRun:  true,
		Modules: []string{"themes,apps"},
	})
	if err != nil {
		t.Fatalf("dry-run archive ApplyPack failed: %v", err)
	}
	if !dryRep.DryRun || dryRep.SnapshotID != "" || !slices.Equal(dryRep.Modules, []string{"themes", "apps"}) {
		t.Fatalf("unexpected dry-run report: %+v", dryRep)
	}
	if _, err := os.Stat(filepath.Join(dstCfg, "kaiki", "themes", "kage.json")); !os.IsNotExist(err) {
		t.Errorf("dry-run wrote theme file")
	}

	repPartial, err := dstSvc.ApplyPack(context.Background(), deploy.PackOptions{
		Path:    archivePath,
		Modules: []string{"apps,themes"},
	})
	if err != nil {
		t.Fatalf("partial ApplyPack failed: %v", err)
	}
	if !slices.Equal(repPartial.Modules, []string{"themes", "apps"}) {
		t.Errorf("modules order = %v, want [themes apps]", repPartial.Modules)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "themes", "kage.json")); got != `{"id":"kage"}`+"\n" {
		t.Errorf("theme not applied on --only=themes,apps: %q", got)
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "targets.json")); got != `{"targets":[]}`+"\n" {
		t.Errorf("targets.json not applied on --only=themes,apps: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dstCfg, "hypr", "user.lua")); !os.IsNotExist(err) {
		t.Errorf("wm user.lua applied despite --only=themes,apps")
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "pkg_user.lst")); got != "neovim\n" {
		t.Errorf("pkg_user.lst changed despite --only=themes,apps: %q", got)
	}

	if _, err := dstSvc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
		t.Fatalf("rollback partial pack failed: %v", err)
	}

	// Full archive apply twice stays idempotent on pkg_user.lst.
	for i := range 2 {
		if _, err := dstSvc.ApplyPack(context.Background(), deploy.PackOptions{Path: archivePath}); err != nil {
			t.Fatalf("full archive apply %d failed: %v", i+1, err)
		}
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "pkg_user.lst")); got != "neovim\nripgrep\nfd\n" {
		t.Errorf("pkg_user.lst after idempotent double apply = %q", got)
	}
	for range 2 {
		if _, err := dstSvc.Rollback(context.Background(), deploy.RollbackOptions{}); err != nil {
			t.Fatalf("rollback failed: %v", err)
		}
	}
	if got := readStr(t, filepath.Join(dstCfg, "kaiki", "pkg_user.lst")); got != "neovim\n" {
		t.Errorf("pkg_user.lst after rollback = %q, want neovim", got)
	}
}

func TestPackSecurityAndManifestValidation(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cfg := filepath.Join(home, ".config")
	origLocal := `{"monitors":["eDP-1"]}` + "\n"
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "local.json"), origLocal)

	svc := deploy.New(deploy.Deps{
		HomeDir:   home,
		ConfigDir: cfg,
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
	})

	traversalTar := filepath.Join(tmp, "traversal.tar.gz")
	writeCustomTarGz(t, traversalTar, []tarSpec{
		{name: "../escape.txt", body: "bad", typ: tar.TypeReg},
	})
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: traversalTar}); !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("path traversal tar err = %v, want ErrInvalidPack", err)
	}

	symlinkTar := filepath.Join(tmp, "symlink.tar.gz")
	writeCustomTarGz(t, symlinkTar, []tarSpec{
		{name: "wm/hypr/user.lua", link: "/etc/passwd", typ: tar.TypeSymlink},
	})
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: symlinkTar}); !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("symlink tar err = %v, want ErrInvalidPack", err)
	}

	for name, content := range map[string]string{
		"bad-module":   `{"version":1,"name":"bad","modules":{"bogus":{"enabled":true}}}`,
		"bad-strategy": `{"version":1,"name":"bad","modules":{"wm":{"strategy":"clobber"}}}`,
	} {
		badDir := filepath.Join(tmp, name)
		mustWriteFile(t, filepath.Join(badDir, "pack.json"), content)
		if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: badDir}); !errors.Is(err, deploy.ErrInvalidPack) {
			t.Errorf("%s err = %v, want ErrInvalidPack", name, err)
		}
	}

	badJSON := filepath.Join(tmp, "bad-json")
	mustWriteFile(t, filepath.Join(badJSON, "pack.json"), `{"version":3,"name":"bad"}`)
	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: badJSON}); !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("bad pack.json version err = %v, want ErrInvalidPack", err)
	}

	if _, err := svc.ApplyPack(context.Background(), deploy.PackOptions{
		Path:    tmp,
		Modules: []string{"not-a-module"},
	}); !errors.Is(err, deploy.ErrInvalidPack) {
		t.Errorf("unknown --only module err = %v, want ErrInvalidPack", err)
	}

	// Single top-level dir unwrapping + rogue local file rejection.
	wrappedTar := filepath.Join(tmp, "wrapped.kaiki-pack.tar.gz")
	writeCustomTarGz(t, wrappedTar, []tarSpec{
		{name: "outer/pack.json", body: `{"version":1,"name":"wrapped","modules":{"packages":{"enabled":true,"strategy":"replace"}}}`, typ: tar.TypeReg},
		{name: "outer/local.json", body: `{"monitors":["HACKED"]}`, typ: tar.TypeReg},
		{name: "outer/packages/pkg_user.lst", body: "fzf\n", typ: tar.TypeReg},
	})
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "pkg_user.lst"), "oldpkg\n")

	rep, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: wrappedTar})
	if err != nil {
		t.Fatalf("wrapped pack Apply failed: %v", err)
	}
	if rep.PackName != "wrapped" || rep.Replaced != 1 {
		t.Errorf("unexpected wrapped pack report: %+v", rep)
	}
	if got := readStr(t, filepath.Join(cfg, "kaiki", "local.json")); got != origLocal {
		t.Errorf("rogue local file overwrote destination: %q", got)
	}
	if got := readStr(t, filepath.Join(cfg, "kaiki", "pkg_user.lst")); got != "fzf\n" {
		t.Errorf("packages replace strategy = %q, want fzf", got)
	}
}

// 0.3 reads no YAML from packs. A pack exported by 0.1 is refused as a whole,
// with the file to convert named, rather than applied without its manifest or
// settings.
func TestPackRefusesYAMLFrom01(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]string{
		"pack.yaml": {
			"pack.yaml":       "version: 1\nname: old\n",
			"wm/overlay.json": `{"clock":{"enabled":false}}`,
		},
		"targets.yaml": {
			"pack.json":         `{"version":1,"name":"mixed"}`,
			"apps/targets.yaml": "targets:\n  - name: foot\n",
		},
		"local.yaml": {
			"local.yaml":    "vault: obsidian\n",
			"hypr/user.lua": "-- user\n",
		},
	}
	for file, files := range cases {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			tmp := t.TempDir()
			home := filepath.Join(tmp, "home")
			cfg := filepath.Join(home, ".config")
			pack := filepath.Join(tmp, "old-pack")
			for rel, body := range files {
				mustWriteFile(t, filepath.Join(pack, rel), body)
			}
			svc := deploy.New(deploy.Deps{
				HomeDir:   home,
				ConfigDir: cfg,
				DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
			})
			_, err := svc.ApplyPack(context.Background(), deploy.PackOptions{Path: pack})
			if !errors.Is(err, deploy.ErrInvalidPack) {
				t.Fatalf("err = %v, want ErrInvalidPack", err)
			}
			if !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "0.1") {
				t.Errorf("err = %q, want it to name %s and 0.1", err, file)
			}
			if _, err := os.Stat(cfg); !os.IsNotExist(err) {
				t.Errorf("a refused pack wrote into the config dir: %v", err)
			}
		})
	}
}

type tarSpec struct {
	name string
	body string
	link string
	typ  byte
}

func writeCustomTarGz(t *testing.T, path string, items []tarSpec) {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for _, it := range items {
		hdr := &tar.Header{
			Name:     it.name,
			Typeflag: it.typ,
			Mode:     0o644,
			Size:     int64(len(it.body)),
			Linkname: it.link,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("WriteHeader %s: %v", it.name, err)
		}
		if len(it.body) > 0 {
			if _, err := tw.Write([]byte(it.body)); err != nil {
				t.Fatalf("Write %s: %v", it.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar Close: %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip Close: %v", err)
	}
	if err := os.WriteFile(filepath.Clean(path), buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write tar.gz: %v", err)
	}
}
