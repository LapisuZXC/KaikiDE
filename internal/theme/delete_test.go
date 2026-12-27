package theme_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func TestDeleteUserThemeBacksUpAndCleansWallpapersAndState(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	userThemes := filepath.Join(home, ".config", "kaiki", "themes")
	wpDir := filepath.Join(dataDir, "wallpapers", "custom")
	stateFile := filepath.Join(home, ".cache", "kaiki", "state.json")
	if err := os.MkdirAll(userThemes, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wpDir, 0o750); err != nil {
		t.Fatal(err)
	}

	themePath := filepath.Join(userThemes, "custom.json")
	wpPath := filepath.Join(wpDir, "01.png")
	writeJSONFile(t, themePath, `{"label":"Custom","colors":{"bg0":"#111114","accent1":"#dcdcde"}}`)
	writeJSONFile(t, wpPath, "png-bytes")

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:       home,
		DataDir:       dataDir,
		UserThemesDir: userThemes,
		StateFile:     stateFile,
	})
	if err := svc.SaveState(theme.State{
		Theme:      "custom",
		Wallpapers: map[string]string{"custom": wpPath, "kage": "/keep/kage.jpg"},
	}); err != nil {
		t.Fatal(err)
	}

	rep, err := svc.Delete("custom", theme.DeleteOptions{})
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if !rep.RemovedThemeFile || rep.RemovedWallpapers != 1 || !rep.CleanedState || rep.BackupPath == "" {
		t.Fatalf("unexpected DeleteReport: %+v", rep)
	}
	if _, err := os.Stat(themePath); !os.IsNotExist(err) {
		t.Errorf("theme JSON still exists at %s", themePath)
	}
	if _, err := os.Stat(wpDir); !os.IsNotExist(err) {
		t.Errorf("wallpaper dir still exists at %s", wpDir)
	}
	if _, err := os.Stat(filepath.Join(rep.BackupPath, "custom.json")); err != nil {
		t.Errorf("backup theme JSON missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(rep.BackupPath, "wallpapers", "01.png")); err != nil {
		t.Errorf("backup wallpaper missing: %v", err)
	}

	st := svc.LoadState()
	if st.Theme != "" {
		t.Errorf("state.Theme = %q, want empty", st.Theme)
	}
	if _, ok := st.Wallpapers["custom"]; ok {
		t.Errorf("state.Wallpapers still contains custom: %+v", st.Wallpapers)
	}
	if st.Wallpapers["kage"] != "/keep/kage.jpg" {
		t.Errorf("unrelated state.Wallpapers[kage] lost: %+v", st.Wallpapers)
	}
}

func TestDeleteOrphanedLegacyThemeWallpapersAndState(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	wpDir := filepath.Join(dataDir, "wallpapers", "orchid")
	stateFile := filepath.Join(home, ".cache", "kaiki", "state.json")
	if err := os.MkdirAll(wpDir, 0o750); err != nil {
		t.Fatal(err)
	}
	wpPath := filepath.Join(wpDir, "01-orchid.png")
	writeJSONFile(t, wpPath, "png-bytes")

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:   home,
		DataDir:   dataDir,
		StateFile: stateFile,
	})
	if err := svc.SaveState(theme.State{
		Theme:      "kage",
		Wallpapers: map[string]string{"orchid": wpPath},
	}); err != nil {
		t.Fatal(err)
	}

	rep, err := svc.Delete("orchid", theme.DeleteOptions{})
	if err != nil {
		t.Fatalf("Delete orphan orchid failed: %v", err)
	}
	if rep.RemovedThemeFile || rep.RemovedWallpapers != 1 || !rep.CleanedState || rep.BackupPath == "" {
		t.Fatalf("unexpected DeleteReport: %+v", rep)
	}
	if _, err := os.Stat(wpDir); !os.IsNotExist(err) {
		t.Errorf("orphan wallpaper dir still exists at %s", wpDir)
	}
	if _, err := os.Stat(filepath.Join(rep.BackupPath, "wallpapers", "01-orchid.png")); err != nil {
		t.Errorf("backup wallpaper missing: %v", err)
	}
	st := svc.LoadState()
	if st.Theme != "kage" {
		t.Errorf("state.Theme = %q, want kage preserved", st.Theme)
	}
}

func TestDeleteDryRunKeepWallpapersAndEdgeErrors(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	dataDir := filepath.Join(home, ".local", "share", "kaiki")
	userThemes := filepath.Join(home, ".config", "kaiki", "themes")
	wpDir := filepath.Join(dataDir, "wallpapers", "custom")
	if err := os.MkdirAll(userThemes, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wpDir, 0o750); err != nil {
		t.Fatal(err)
	}
	themePath := filepath.Join(userThemes, "custom.json")
	wpPath := filepath.Join(wpDir, "01.png")
	writeJSONFile(t, themePath, `{"label":"Custom","colors":{"bg0":"#111114","accent1":"#dcdcde"}}`)
	writeJSONFile(t, wpPath, "png-bytes")

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:       home,
		DataDir:       dataDir,
		UserThemesDir: userThemes,
		StateFile:     filepath.Join(home, ".cache", "kaiki", "state.json"),
	})

	if _, err := svc.Delete("kage", theme.DeleteOptions{}); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Errorf("Delete built-in kage err = %v, want ErrInvalidTheme", err)
	}
	if _, err := svc.Delete("missing-theme", theme.DeleteOptions{}); !errors.Is(err, theme.ErrNotFound) {
		t.Errorf("Delete missing err = %v, want ErrNotFound", err)
	}

	dryRep, err := svc.Delete("custom", theme.DeleteOptions{DryRun: true})
	if err != nil {
		t.Fatalf("Delete dry-run failed: %v", err)
	}
	if !dryRep.DryRun || !dryRep.RemovedThemeFile || dryRep.RemovedWallpapers != 1 || dryRep.BackupPath == "" {
		t.Fatalf("unexpected dry-run report: %+v", dryRep)
	}
	if _, err := os.Stat(themePath); err != nil {
		t.Errorf("dry-run deleted theme JSON: %v", err)
	}
	if _, err := os.Stat(wpPath); err != nil {
		t.Errorf("dry-run deleted wallpaper: %v", err)
	}

	keepRep, err := svc.Delete("custom", theme.DeleteOptions{KeepWallpapers: true})
	if err != nil {
		t.Fatalf("Delete keep-wallpapers failed: %v", err)
	}
	if !keepRep.RemovedThemeFile || keepRep.RemovedWallpapers != 0 {
		t.Fatalf("unexpected keep-wallpapers report: %+v", keepRep)
	}
	if _, err := os.Stat(wpPath); err != nil {
		t.Errorf("keep-wallpapers removed wallpaper: %v", err)
	}
}
