package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type fakeFontRunner struct {
	mu      sync.Mutex
	calls   [][]string
	fcList  string
	fcQuery map[string]string
}

func (f *fakeFontRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string{name}, args...))
	switch name {
	case "fc-list":
		return f.fcList, "", nil
	case "fc-query":
		if len(args) > 0 {
			p := args[len(args)-1]
			if out, ok := f.fcQuery[filepath.Base(p)]; ok {
				return out, "", nil
			}
		}
		return "", "", nil
	default:
		return "", "", nil
	}
}

func (f *fakeFontRunner) countBin(bin string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if len(c) > 0 && c[0] == bin {
			n++
		}
	}
	return n
}

func TestPerThemeFontPersistenceSwitchAndReset(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config")
	for _, d := range []string{
		filepath.Join(cfgDir, "gtk-3.0"),
		filepath.Join(cfgDir, "qt6ct"),
		filepath.Join(cfgDir, "kitty"),
		filepath.Join(cfgDir, "rofi"),
		filepath.Join(cfgDir, "swaync"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	runner := &fakeFontRunner{
		fcList: "Inter\t0\t/usr/share/fonts/Inter.ttf\nIosevka Nerd Font\t100\t/usr/share/fonts/Iosevka.ttf\n",
	}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: cfgDir,
		CacheDir:  filepath.Join(home, ".cache", "kaiki"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:    runner,
	})

	ctx := context.Background()
	if _, err := svc.Apply(ctx, "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply yomi: %v", err)
	}

	sz := 12
	cat, err := svc.ApplyFonts(ctx, "", theme.FontConfig{UI: "Inter", Mono: "Iosevka Nerd Font", Size: &sz}, theme.FontsReset{})
	if err != nil {
		t.Fatalf("ApplyFonts yomi: %v", err)
	}
	if cat.ThemeID != "yomi" || !cat.HasOverride || cat.Active.UI != "Inter" || cat.Active.Mono != "Iosevka Nerd Font" || cat.Active.Size != 12 {
		t.Fatalf("unexpected catalog after ApplyFonts: %+v", cat)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "gtk-3.0", "settings.ini")); !strings.Contains(got, "gtk-font-name=Inter 12") {
		t.Errorf("gtk settings not updated immediately:\n%s", got)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "kitty", "theme.conf")); !strings.Contains(got, "font_family Iosevka Nerd Font") {
		t.Errorf("kitty theme.conf not updated immediately:\n%s", got)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "rofi", "theme.rasi")); !strings.Contains(got, `font: "Inter 12";`) {
		t.Errorf("rofi theme.rasi missing font directive:\n%s", got)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "swaync", "theme.css")); !strings.Contains(got, `font-family: "Inter", "Iosevka Nerd Font"`) {
		t.Errorf("swaync theme.css missing font-family:\n%s", got)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "fontconfig", "conf.d", "99-kaiki-theme.conf")); !strings.Contains(got, "<string>Inter</string>") || !strings.Contains(got, "<string>Iosevka Nerd Font</string>") {
		t.Errorf("fontconfig 99-kaiki-theme.conf not updated:\n%s", got)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "qt6ct", "qt6ct.conf")); !strings.Contains(got, `fixed="Iosevka Nerd Font,12,`) || !strings.Contains(got, `general="Inter,12,`) {
		t.Errorf("qt6ct.conf [Fonts] not updated:\n%s", got)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "kdeglobals")); !strings.Contains(got, "font=Inter,12,") || !strings.Contains(got, "fixed=Iosevka Nerd Font,12,") {
		t.Errorf("kdeglobals [General] font/fixed not updated:\n%s", got)
	}

	// Switch to kage: must apply kage defaults without leaking yomi's fonts.
	if _, err := svc.Apply(ctx, "kage", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply kage: %v", err)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "gtk-3.0", "settings.ini")); !strings.Contains(got, "gtk-font-name=JetBrainsMono Nerd Font 10") {
		t.Errorf("kage inherited stale font override:\n%s", got)
	}

	// Switch back to yomi: must restore yomi's saved fonts.
	if _, err := svc.Apply(ctx, "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("re-Apply yomi: %v", err)
	}
	if got := readFileStr(t, filepath.Join(cfgDir, "gtk-3.0", "settings.ini")); !strings.Contains(got, "gtk-font-name=Inter 12") {
		t.Errorf("switching back to yomi lost font override:\n%s", got)
	}

	// Reset yomi to theme defaults.
	resetCat, err := svc.ApplyFonts(ctx, "yomi", theme.FontConfig{}, theme.FontsReset{Theme: true})
	if err != nil {
		t.Fatalf("reset ApplyFonts: %v", err)
	}
	if resetCat.HasOverride || resetCat.Active.UI != "JetBrainsMono Nerd Font" || resetCat.Active.Size != 10 {
		t.Errorf("reset catalog unexpected: %+v", resetCat)
	}
}

func TestFontImportListAndDeleteCleanup(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	fontsDir := filepath.Join(home, ".local", "share", "fonts", "kaiki")
	srcDir := t.TempDir()

	ttfPath := filepath.Join(srcDir, "CustomSans.ttf")
	otfPath := filepath.Join(srcDir, "CustomMono.otf")
	badMagic := filepath.Join(srcDir, "broken.ttf")
	badExt := filepath.Join(srcDir, "notes.txt")
	writeRawFile(t, ttfPath, append([]byte{0x00, 0x01, 0x00, 0x00}, []byte("ttf-body-data")...))
	writeRawFile(t, otfPath, append([]byte("OTTO"), []byte("otf-body-data")...))
	writeRawFile(t, badMagic, []byte("not-a-font-file"))
	writeRawFile(t, badExt, []byte("hello"))

	runner := &fakeFontRunner{
		fcList: "Inter\t0\t/usr/share/fonts/Inter.ttf\n" +
			"Custom Sans\t0\t" + filepath.Join(fontsDir, "CustomSans.ttf") + "\n" +
			"Custom Mono\t100\t" + filepath.Join(fontsDir, "CustomMono.otf") + "\n",
		fcQuery: map[string]string{
			"CustomSans.ttf": "Custom Sans\t0\n",
			"CustomMono.otf": "Custom Mono\t100\n",
		},
	}
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		ConfigDir: filepath.Join(home, ".config"),
		CacheDir:  filepath.Join(home, ".cache", "kaiki"),
		DataDir:   filepath.Join(home, ".local", "share", "kaiki"),
		LookPath:  func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:    runner,
	})

	ctx := context.Background()
	imp, err := svc.ImportFonts(ctx, []string{ttfPath, otfPath, badMagic, badExt})
	if err != nil {
		t.Fatalf("ImportFonts: %v", err)
	}
	if len(imp.Imported) != 2 || len(imp.Failed) != 2 {
		t.Fatalf("ImportFonts got imported=%d failed=%d (%+v)", len(imp.Imported), len(imp.Failed), imp)
	}
	if runner.countBin("fc-cache") == 0 {
		t.Errorf("expected fc-cache call after font import")
	}

	cat, err := svc.ListFonts(ctx)
	if err != nil {
		t.Fatalf("ListFonts: %v", err)
	}
	if len(cat.Imported) != 2 {
		t.Fatalf("cat.Imported len = %d, want 2", len(cat.Imported))
	}
	var foundManagedMono bool
	for _, fam := range cat.Families {
		if fam.Family == "Custom Mono" && fam.Mono && fam.Managed {
			foundManagedMono = true
		}
	}
	if !foundManagedMono {
		t.Errorf("expected managed mono family in cat.Families: %+v", cat.Families)
	}

	// Bind active theme UI font to Custom Sans, then remove CustomSans.ttf from disk + fc-list.
	if _, err := svc.ApplyFonts(ctx, "", theme.FontConfig{UI: "Custom Sans"}, theme.FontsReset{}); err != nil {
		t.Fatalf("ApplyFonts Custom Sans: %v", err)
	}
	runner.mu.Lock()
	runner.fcList = "Inter\t0\t/usr/share/fonts/Inter.ttf\nCustom Mono\t100\t" + filepath.Join(fontsDir, "CustomMono.otf") + "\n"
	runner.mu.Unlock()

	affected, err := svc.DeleteFont(ctx, "CustomSans.ttf")
	if err != nil {
		t.Fatalf("DeleteFont CustomSans.ttf: %v", err)
	}
	if !affected {
		t.Errorf("expected active theme to be affected when active UI font family was deleted")
	}
	afterCat, err := svc.ListFonts(ctx)
	if err != nil {
		t.Fatalf("ListFonts after delete: %v", err)
	}
	if afterCat.Active.UI != "JetBrainsMono Nerd Font" {
		t.Errorf("expected UI font to revert to default after delete, got %q", afterCat.Active.UI)
	}

	// Security checks: traversal, missing file, symlink rejection.
	if _, err := svc.DeleteFont(ctx, "../evil.ttf"); !errors.Is(err, theme.ErrInvalidFont) {
		t.Errorf("traversal err = %v, want ErrInvalidFont", err)
	}
	if _, err := svc.DeleteFont(ctx, "missing.ttf"); !errors.Is(err, theme.ErrNotFound) {
		t.Errorf("missing err = %v, want ErrNotFound", err)
	}
	symTarget := filepath.Join(srcDir, "outside.ttf")
	writeRawFile(t, symTarget, []byte{0x00, 0x01, 0x00, 0x00})
	if err := os.Symlink(symTarget, filepath.Join(fontsDir, "sym.ttf")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DeleteFont(ctx, "sym.ttf"); !errors.Is(err, theme.ErrInvalidFont) {
		t.Errorf("symlink delete err = %v, want ErrInvalidFont", err)
	}
}

func writeRawFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
