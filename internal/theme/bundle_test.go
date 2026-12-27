package theme_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestThemeBundleExportImportRoundTripAndApply(t *testing.T) {
	t.Parallel()

	srcHome := t.TempDir()
	srcCfg := filepath.Join(srcHome, ".config")
	srcData := filepath.Join(srcHome, ".local", "share", "kaiki")
	srcFonts := filepath.Join(srcHome, ".local", "share", "fonts", "kaiki")
	srcWP := filepath.Join(srcData, "wallpapers", "yomi")
	srcLogos := filepath.Join(srcData, "logos")
	srcCursor := filepath.Join(srcHome, ".local", "share", "icons", "Test-Cursor")

	for _, d := range []string{
		filepath.Join(srcCfg, "kaiki", "themes"),
		srcFonts, srcWP, srcLogos, filepath.Join(srcCursor, "cursors"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	writeRawFile(t, filepath.Join(srcWP, "01-dusk.png"), []byte("png-01"))
	writeRawFile(t, filepath.Join(srcWP, "02-moon.png"), []byte("png-02"))
	writeRawFile(t, filepath.Join(srcLogos, "cat.png"), []byte(fakePNG+"logo"))
	writeRawFile(t, filepath.Join(srcFonts, "BundleSans.ttf"), append([]byte{0x00, 0x01, 0x00, 0x00}, []byte("font-data")...))
	writeRawFile(t, filepath.Join(srcCursor, "index.theme"), []byte("[Icon Theme]\nName=Test-Cursor\n"))
	writeRawFile(t, filepath.Join(srcCursor, "cursors", "left_ptr"), []byte("xcur"))
	writeJSONFile(t, filepath.Join(srcCfg, "kaiki", "themes", "bundle-src.json"), `{
		"extends": "yomi",
		"label": "Bundle Source",
		"fastfetch": {"logo": "cat.png", "width": 28},
		"cursor": "Test-Cursor"
	}`)

	runner := &fakeFontRunner{
		fcList: "Bundle Sans\t0\t" + filepath.Join(srcFonts, "BundleSans.ttf") + "\n",
		fcQuery: map[string]string{
			"BundleSans.ttf": "Bundle Sans\t0\n",
		},
	}
	srcSvc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  srcHome,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:   runner,
	})

	ctx := context.Background()
	if _, err := srcSvc.Apply(ctx, "bundle-src", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply bundle-src: %v", err)
	}
	sz := 12
	if _, err := srcSvc.ApplyFonts(ctx, "bundle-src", theme.FontConfig{UI: "Bundle Sans", Size: &sz}, theme.FontsReset{}); err != nil {
		t.Fatalf("ApplyFonts bundle-src: %v", err)
	}
	// Fake bundled yomi wallpapers under bundle-src so SetWallpaper + Export test full cycle cleanly.
	wpDir := filepath.Join(srcData, "wallpapers", "bundle-src")
	if err := os.MkdirAll(wpDir, 0o750); err != nil {
		t.Fatal(err)
	}
	activeWP := filepath.Join(wpDir, "02-custom.png")
	writeRawFile(t, activeWP, []byte("png-active"))
	if _, err := srcSvc.SetWallpaper(ctx, activeWP, true); err != nil {
		t.Fatalf("SetWallpaper: %v", err)
	}

	archivePath := filepath.Join(t.TempDir(), "bundle-src.kaiki-theme.tar.gz")
	expRep, err := srcSvc.Export(ctx, "bundle-src", archivePath, theme.ExportOptions{
		ClockOverride: &theme.ClockConfig{Style: "cyber", Position: "bottom-right", Size: "L"},
		AnimOverride:  &theme.AnimConfig{WindowStyle: "burn", Intensity: "full", Speed: "fast"},
	})
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	if expRep.Wallpapers != 1 || expRep.Logos != 1 || expRep.Fonts != 1 || expRep.Cursors != 2 || expRep.Bytes == 0 {
		t.Fatalf("unexpected ExportReport: %+v", expRep)
	}

	// Import into an empty destination home under --as=clone-test.
	dstHome := t.TempDir()
	dstRunner := &fakeFontRunner{}
	dstSvc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  dstHome,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:   dstRunner,
	})
	impRep, err := dstSvc.Import(ctx, archivePath, theme.ImportOptions{AsID: "clone-test"})
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if impRep.ThemeID != "clone-test" || impRep.Wallpapers != 1 || impRep.Logos != 1 || impRep.Fonts != 1 || impRep.Cursors != 2 || impRep.Overwritten {
		t.Fatalf("unexpected ImportReport: %+v", impRep)
	}

	loaded, err := dstSvc.Load("clone-test")
	if err != nil {
		t.Fatalf("Load clone-test: %v", err)
	}
	if loaded.Fonts.UI != "Bundle Sans" || loaded.Fonts.Size != 12 ||
		loaded.Clock.Style != "cyber" || loaded.Clock.Position != "bottom-right" ||
		loaded.Anim.WindowStyle != "burn" || loaded.Cursor != "Test-Cursor" ||
		loaded.DefaultWallpaper != "02-custom.png" ||
		loaded.Fastfetch.Logo != "cat.png" || loaded.Fastfetch.Width != 28 {
		t.Fatalf("imported theme lost baked overrides: %+v", loaded)
	}
	if dstRunner.countBin("fc-cache") == 0 {
		t.Errorf("expected fc-cache call on importing bundle with fonts/")
	}
	if !pathExistsForTest(filepath.Join(dstHome, ".local", "share", "kaiki", "wallpapers", "clone-test", "02-custom.png")) {
		t.Errorf("imported wallpaper missing")
	}
	if got := readFileStr(t, filepath.Join(dstHome, ".local", "share", "kaiki", "logos", "cat.png")); got != fakePNG+"logo" {
		t.Errorf("imported logo = %q, want the exported bytes", got)
	}
	if !pathExistsForTest(filepath.Join(dstHome, ".local", "share", "fonts", "kaiki", "BundleSans.ttf")) {
		t.Errorf("imported font missing")
	}
	if !pathExistsForTest(filepath.Join(dstHome, ".local", "share", "icons", "Test-Cursor", "index.theme")) {
		t.Errorf("imported cursor missing")
	}
}

func TestThemeBundleRawExportCollisionDryRunAndForce(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	if err := os.MkdirAll(filepath.Join(cfgDir, "kaiki", "themes"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "themes", "raw-child.json"), `{
		"extends": "yomi",
		"label": "Raw Child",
		"colors": {"bg0": "#0e0d12", "accent1": "#a6e3a1"}
	}`)

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	})
	rawArc := filepath.Join(t.TempDir(), "raw-child.tar.gz")
	if _, err := svc.Export(context.Background(), "raw-child", rawArc, theme.ExportOptions{Raw: true}); err != nil {
		t.Fatalf("raw Export failed: %v", err)
	}

	rawJSON := readTarEntryText(t, rawArc, "theme.json")
	var parsed theme.RawTheme
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		t.Fatalf("unmarshal exported theme.json: %v", err)
	}
	if parsed.Extends != "yomi" {
		t.Errorf("raw export Extends = %q, want yomi", parsed.Extends)
	}

	// Collision with a theme edited since fails without Force.
	writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "themes", "raw-child.json"), `{
		"extends": "yomi",
		"label": "Edited",
		"colors": {"bg0": "#0e0d12", "accent1": "#a6e3a1"}
	}`)
	if _, err := svc.Import(context.Background(), rawArc, theme.ImportOptions{}); !errors.Is(err, theme.ErrAlreadyExists) {
		t.Errorf("collision err = %v, want ErrAlreadyExists", err)
	}

	// DryRun succeeds with Force and writes no backup/files.
	dryRep, err := svc.Import(context.Background(), rawArc, theme.ImportOptions{Force: true, DryRun: true})
	if err != nil || !dryRep.DryRun || !dryRep.Overwritten || dryRep.BackupPath != "" {
		t.Fatalf("unexpected dry-run ImportReport: (%+v, %v)", dryRep, err)
	}

	// Real Force import creates backup and overwrites cleanly.
	forceRep, err := svc.Import(context.Background(), rawArc, theme.ImportOptions{Force: true})
	if err != nil || !forceRep.Overwritten || forceRep.BackupPath == "" || !pathExistsForTest(forceRep.BackupPath) {
		t.Fatalf("force ImportReport unexpected: (%+v, %v)", forceRep, err)
	}

	// Unpacked directory import works cleanly under --as.
	unpacked := t.TempDir()
	writeJSONFile(t, filepath.Join(unpacked, "theme.json"), `{"label":"Dir Theme","colors":{"bg0":"#101114","accent1":"#5ce1e6"}}`)
	dirRep, err := svc.Import(context.Background(), unpacked, theme.ImportOptions{AsID: "from-dir"})
	if err != nil || dirRep.ThemeID != "from-dir" {
		t.Fatalf("dir Import = (%+v, %v)", dirRep, err)
	}
}

func TestThemeBundleSecurityRejectsUnsafeArchivesAndBadThemes(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	})

	cases := []struct {
		name    string
		entries []tarEntrySpec
		wantErr error
	}{
		{
			name: "dotdot traversal",
			entries: []tarEntrySpec{
				{name: "theme.json", body: `{"label":"Ok","colors":{"bg0":"#101114","accent1":"#5ce1e6"}}`},
				{name: "../../evil.txt", body: "boom"},
			},
			wantErr: theme.ErrInvalidBundle,
		},
		{
			name: "absolute entry path",
			entries: []tarEntrySpec{
				{name: "/etc/evil", body: "boom"},
			},
			wantErr: theme.ErrInvalidBundle,
		},
		{
			name: "symlink entry",
			entries: []tarEntrySpec{
				{name: "theme.json", body: `{"label":"Ok","colors":{"bg0":"#101114","accent1":"#5ce1e6"}}`},
				{name: "wallpapers/sym.png", typ: tar.TypeSymlink, link: "/etc/passwd"},
			},
			wantErr: theme.ErrInvalidBundle,
		},
		{
			name: "invalid font magic bytes",
			entries: []tarEntrySpec{
				{name: "theme.json", body: `{"id":"badfont","label":"Bad Font","colors":{"bg0":"#101114","accent1":"#5ce1e6"}}`},
				{name: "fonts/evil.ttf", body: "not-really-a-ttf"},
			},
			wantErr: theme.ErrInvalidFont,
		},
		{
			name: "low wcag contrast rejected before install",
			entries: []tarEntrySpec{
				{name: "theme.json", body: `{"id":"badwcag","label":"Bad WCAG","colors":{"bg0":"#101114","fg0":"#18181c","accent1":"#16161a","accent1_fg":"#1a1a1f"}}`},
				{name: "wallpapers/01.png", body: "png"},
			},
			wantErr: theme.ErrInvalidTheme,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			arc := writeSyntheticTarGz(t, tc.entries)
			if _, err := svc.Import(context.Background(), arc, theme.ImportOptions{}); !errors.Is(err, tc.wantErr) {
				t.Errorf("Import(%s) err = %v, want %v", tc.name, err, tc.wantErr)
			}
			if pathExistsForTest(filepath.Join(home, ".config", "kaiki", "themes", "badwcag.json")) ||
				pathExistsForTest(filepath.Join(home, ".config", "kaiki", "themes", "badfont.json")) {
				t.Errorf("failed import left partial theme file behind")
			}
		})
	}
}

// fakePNG is the PNG signature: enough for bundle import, which checks only that.
const fakePNG = "\x89PNG\r\n\x1a\n"

type tarEntrySpec struct {
	name string
	body string
	typ  byte
	link string
}

func writeSyntheticTarGz(t *testing.T, specs []tarEntrySpec) string {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	for _, s := range specs {
		typ := s.typ
		if typ == 0 {
			typ = tar.TypeReg
		}
		hdr := &tar.Header{
			Name:     s.name,
			Mode:     0o644,
			Size:     int64(len(s.body)),
			Typeflag: typ,
			Linkname: s.link,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if typ == tar.TypeReg {
			if _, err := tw.Write([]byte(s.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	_ = tw.Close()
	_ = gw.Close()
	p := filepath.Join(t.TempDir(), "test.tar.gz")
	if err := os.WriteFile(p, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func readTarEntryText(t *testing.T, arcPath, targetName string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(arcPath))
	if err != nil {
		t.Fatal(err)
	}
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gr.Close() }()
	tr := tar.NewReader(gr)
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			break
		}
		if nextErr != nil {
			t.Fatal(nextErr)
		}
		if strings.TrimPrefix(hdr.Name, "./") == targetName {
			b, _ := io.ReadAll(tr)
			return string(b)
		}
	}
	t.Fatalf("%s not found in %s", targetName, arcPath)
	return ""
}

func TestThemeBundleImportApplyDeleteZeroArtifactsAndProtectsSiblings(t *testing.T) {
	t.Parallel()

	for _, noBackup := range []bool{true, false} {
		name := "with-backup"
		if noBackup {
			name = "no-backup"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			verifyImportApplyDeleteIsolation(t, noBackup)
		})
	}
}

func verifyImportApplyDeleteIsolation(t *testing.T, noBackup bool) {
	t.Helper()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	fontsDir := filepath.Join(home, ".local", "share", "fonts", "kaiki")
	sibWP := filepath.Join(dataDir, "wallpapers", "sibling")
	sibLogos := filepath.Join(dataDir, "logos")
	sharedCursorDir := filepath.Join(home, ".local", "share", "icons", "SharedCursor")
	for _, d := range []string{
		filepath.Join(cfgDir, "kaiki", "themes"),
		filepath.Join(cfgDir, "gtk-3.0"),
		filepath.Join(cfgDir, "qt5ct"),
		filepath.Join(cfgDir, "qt6ct"),
		fontsDir, sibWP, sibLogos,
		filepath.Join(sharedCursorDir, "cursors"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	writeRawFile(t, filepath.Join(sibWP, "01-sib.png"), []byte("sib-wp"))
	writeRawFile(t, filepath.Join(sibLogos, "sib-logo.png"), []byte(fakePNG+"sib-logo"))
	writeRawFile(t, filepath.Join(fontsDir, "SibFont.ttf"), append([]byte{0x00, 0x01, 0x00, 0x00}, []byte("sib-font")...))
	writeRawFile(t, filepath.Join(sharedCursorDir, "index.theme"), []byte("[Icon Theme]\nName=SharedCursor\n"))
	writeRawFile(t, filepath.Join(sharedCursorDir, "cursors", "left_ptr"), []byte("sib-cursor"))
	writeJSONFile(t, filepath.Join(cfgDir, "kaiki", "themes", "sibling.json"), `{
		"label": "Sibling Theme",
		"fastfetch": {"logo": "sib-logo.png"},
		"cursor": "SharedCursor",
		"colors": {"bg0": "#0e0d12", "accent1": "#c4b5dc"}
	}`)

	runner := &fakeFontRunner{}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:   runner,
	})
	ctx := context.Background()
	if _, err := svc.Apply(ctx, "sibling", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply sibling: %v", err)
	}
	if _, err := svc.ApplyFonts(ctx, "sibling", theme.FontConfig{UI: "SibFont"}, theme.FontsReset{}); err != nil {
		t.Fatalf("ApplyFonts sibling: %v", err)
	}

	// Build bundle containing unique assets + colliding SharedCursor (must NOT be claimed/deleted).
	impArc := writeSyntheticTarGz(t, []tarEntrySpec{
		{name: "theme.json", body: `{"id":"imported-test","label":"Imported Test","fastfetch":{"logo":"imp-logo.png"},"cursor":"ImportedCursor","colors":{"bg0":"#0a0d16","accent1":"#4ff0e5"}}`},
		{name: "wallpapers/01-imp.png", body: "imp-wp-1"},
		{name: "wallpapers/02-imp.png", body: "imp-wp-2"},
		{name: "logos/imp-logo.png", body: fakePNG + "imp-logo"},
		// A sibling's logo with the same name must not be claimed or replaced.
		{name: "logos/sib-logo.png", body: fakePNG + "hijacked"},
		{name: "fonts/ImpFont.ttf", body: string(append([]byte{0x00, 0x01, 0x00, 0x00}, []byte("imp-font")...))},
		{name: "cursors/ImportedCursor/index.theme", body: "[Icon Theme]\nName=ImportedCursor\n"},
		{name: "cursors/ImportedCursor/cursors/left_ptr", body: string(solidCursor(2, 0xffffffff))},
		{name: "cursors/SharedCursor/index.theme", body: "[Icon Theme]\nName=Hijacked\n"},
	})

	impRep, err := svc.Import(ctx, impArc, theme.ImportOptions{})
	if err != nil {
		t.Fatalf("Import failed: %v", err)
	}
	if impRep.Wallpapers != 2 || impRep.Logos != 2 || impRep.Fonts != 1 {
		t.Fatalf("unexpected ImportReport: %+v", impRep)
	}
	// Pre-existing SharedCursor must stay untouched.
	if got := readFileStr(t, filepath.Join(sharedCursorDir, "index.theme")); !strings.Contains(got, "Name=SharedCursor") {
		t.Fatalf("shared pre-existing cursor was overwritten: %q", got)
	}

	if _, err := svc.Apply(ctx, "imported-test", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply imported-test: %v", err)
	}
	if _, err := svc.ApplyFonts(ctx, "imported-test", theme.FontConfig{UI: "ImpFont"}, theme.FontsReset{}); err != nil {
		t.Fatalf("ApplyFonts imported-test: %v", err)
	}

	// The settings hub listed the cursors: the imported one has a preview in the cache.
	if got := previewOf(t, svc.CursorPreviews(), "ImportedCursor"); !pathExistsForTest(got.Preview) {
		t.Fatalf("no preview of the imported cursor: %+v", got)
	}

	delRep, err := svc.Delete("imported-test", theme.DeleteOptions{NoBackup: noBackup})
	if err != nil {
		t.Fatalf("Delete imported-test failed: %v", err)
	}
	if !delRep.RemovedThemeFile || delRep.RemovedWallpapers != 2 || delRep.RemovedLogos != 1 || delRep.RemovedFonts != 1 || delRep.RemovedCursors != 1 || delRep.RemovedArtifacts < 3 || !delRep.CleanedState {
		t.Fatalf("unexpected DeleteReport: %+v", delRep)
	}

	// Verify ZERO leftover files matching imported-test outside backups/.
	forbidden := []string{"imported-test", "imp-logo.png", "ImpFont.ttf", "ImportedCursor"}
	backupPrefix := filepath.Join(dataDir, "backups") + string(filepath.Separator)
	_ = filepath.WalkDir(home, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !noBackup && (path == filepath.Join(dataDir, "backups") || strings.HasPrefix(path, backupPrefix)) {
			return nil
		}
		for _, tok := range forbidden {
			if strings.Contains(path, tok) {
				t.Errorf("leftover artifact found after delete: %s (matched %q)", path, tok)
			}
		}
		return nil
	})

	// Verify state.json and fonts.json cleaned imported-test and preserved sibling.
	st := svc.LoadState()
	if st.Theme == "imported-test" {
		t.Errorf("state.Theme still points to deleted theme")
	}
	if _, ok := st.Wallpapers["imported-test"]; ok {
		t.Errorf("state.Wallpapers still has imported-test")
	}
	if st.Wallpapers["sibling"] == "" {
		t.Errorf("sibling wallpaper reference lost in state.json: %+v", st)
	}
	fontsRaw := readFileStr(t, filepath.Join(cfgDir, "kaiki", "fonts.json"))
	if strings.Contains(fontsRaw, "imported-test") || !strings.Contains(fontsRaw, "sibling") {
		t.Errorf("fonts.json cleanup broken:\n%s", fontsRaw)
	}

	// Verify every sibling file and built-in theme remain completely intact.
	for _, sibPath := range []string{
		filepath.Join(cfgDir, "kaiki", "themes", "sibling.json"),
		filepath.Join(sibWP, "01-sib.png"),
		filepath.Join(sibLogos, "sib-logo.png"),
		filepath.Join(fontsDir, "SibFont.ttf"),
		filepath.Join(sharedCursorDir, "index.theme"),
		filepath.Join(home, ".local", "share", "themes", "kaiki-sibling", "gtk-3.0", "gtk.css"),
		filepath.Join(cfgDir, "qt6ct", "colors", "kaiki-sibling.conf"),
	} {
		if !pathExistsForTest(sibPath) {
			t.Errorf("sibling asset missing after deleting imported theme: %s", sibPath)
		}
	}
	if got := readFileStr(t, filepath.Join(sibLogos, "sib-logo.png")); got != fakePNG+"sib-logo" {
		t.Errorf("sibling logo was replaced by the import: %q", got)
	}
	if _, err := svc.Load("sibling"); err != nil {
		t.Errorf("Load(sibling) failed after delete: %v", err)
	}
	if _, err := svc.Load("yomi"); err != nil {
		t.Errorf("Load(yomi) failed after delete: %v", err)
	}
}

// git archive and the source downloads of GitHub and GitLab start with a pax
// global header that names the commit.
func TestImportTakesAGitArchive(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	body := `{"id":"from-git","colors":{"bg0":"#0a0d16","accent1":"#4ff0e5"}}`
	for _, hdr := range []*tar.Header{
		{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": "0123abc"}},
		{Typeflag: tar.TypeDir, Name: "mytheme-main/", Mode: 0o755},
		{Typeflag: tar.TypeReg, Name: "mytheme-main/theme.json", Mode: 0o644, Size: int64(len(body))},
	} {
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(tw.Close(), gw.Close()); err != nil {
		t.Fatal(err)
	}
	arc := filepath.Join(t.TempDir(), "mytheme.tar.gz")
	writeRawFile(t, arc, buf.Bytes())

	svc := newWithBaseThemes(t, theme.Deps{HomeDir: t.TempDir()})
	rep, err := svc.Import(context.Background(), arc, theme.ImportOptions{})
	if err != nil || rep.ThemeID != "from-git" {
		t.Errorf("Import = (%+v, %v), want from-git", rep, err)
	}
}

// wallpaper_dir and emblem were documented theme fields that nothing read.
// Files and bundles that carry them still load, and an emblem an earlier
// version installed still goes with its theme.
func TestRetiredThemeFieldsStillLoad(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	svc := newWithBaseThemes(t, theme.Deps{HomeDir: home})
	ctx := context.Background()
	arc := writeSyntheticTarGz(t, []tarEntrySpec{
		{name: "theme.json", body: `{"id":"old","wallpaper_dir":"wallpapers/shared","emblem":"moon.svg","colors":{"bg0":"#0a0d16","accent1":"#4ff0e5"}}`},
		{name: "wallpapers/a.png", body: "png"},
		{name: "emblems/moon.svg", body: "<svg/>"},
	})
	if _, err := svc.Import(ctx, arc, theme.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	if pathExistsForTest(filepath.Join(dataDir, "emblems")) {
		t.Error("import installed an emblem nothing shows")
	}
	if got := readFileStr(t, filepath.Join(home, ".config", "kaiki", "themes", "old.json")); strings.Contains(got, "emblem") || strings.Contains(got, "wallpaper_dir") {
		t.Errorf("the imported theme keeps the retired fields:\n%s", got)
	}

	// As an earlier version left it.
	emblem := filepath.Join(dataDir, "emblems", "moon.svg")
	mustWriteThemeFile(t, emblem, "<svg/>")
	mustWriteThemeFile(t, filepath.Join(dataDir, "manifests", "old.json"), `{"theme_id":"old","wallpapers":["a.png"],"emblems":["moon.svg"]}`)
	if _, err := svc.Import(ctx, arc, theme.ImportOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	rep, err := svc.Delete("old", theme.DeleteOptions{})
	if err != nil || rep.RemovedEmblems != 1 || pathExistsForTest(emblem) {
		t.Errorf("Delete = (%+v, %v), want the old emblem removed", rep, err)
	}
}
