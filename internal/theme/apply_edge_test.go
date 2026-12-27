package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

var errFakeHyprReload = errors.New("hypr reload failed")

func TestApplyPartialFailurePreservesSiblingsAndCorruptObsidian(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	vaultDir := filepath.Join(home, "vault")
	seedInstalledAppDirs(t, home, vaultDir)

	// Corrupt appearance.json; obsidian must fail without overwriting the user's file.
	corruptContent := `{corrupt-user-settings`
	apPath := filepath.Join(vaultDir, ".obsidian", "appearance.json")
	writeJSONFile(t, apPath, corruptContent)

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:        home,
		WaylandDisplay: "wayland-1",
		Hypr:           &fakeHypr{err: errFakeHyprReload},
		Kitty:          &fakeKitty{},
		Runner:         &fakeRunner{},
		Signaler:       &fakeSignaler{},
		ProcDir:        t.TempDir(),
		LookPath:       func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})

	rep, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply returned fatal error on partial target failure: %v", err)
	}
	if rep.Failed != 2 || rep.Applied != 16 {
		t.Fatalf("ApplyReport = %+v, want 2 failed (hyprland, obsidian) and 16 applied", rep)
	}
	if got := readFileStr(t, apPath); got != corruptContent {
		t.Errorf("corrupt appearance.json was overwritten: got %q, want original %q", got, corruptContent)
	}
}

func TestApplyRejectsInvalidWCAGBeforeWritingAnyFiles(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	userThemes := filepath.Join(home, ".config", "kaiki", "themes")
	if err := os.MkdirAll(userThemes, 0o750); err != nil {
		t.Fatalf("mkdir user themes: %v", err)
	}
	writeJSONFile(t, filepath.Join(userThemes, "low-contrast.json"), `{
		"label": "Low Contrast",
		"colors": {"bg0": "#101114", "fg0": "#181a1f", "accent1": "#14161b"}
	}`)

	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})

	if _, err := svc.Apply(context.Background(), "low-contrast", theme.ApplyOptions{NoNotify: true}); !errors.Is(err, theme.ErrInvalidTheme) {
		t.Fatalf("Apply low-contrast err = %v, want ErrInvalidTheme", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "kitty", "theme.conf")); !os.IsNotExist(err) {
		t.Errorf("invalid theme must not write any target config files")
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "kaiki", "state.json")); !os.IsNotExist(err) {
		t.Errorf("invalid theme must not write state.json")
	}
}

func TestApplyPersistsStateAndCyclesNextPrev(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(string) (string, error) { return "", os.ErrNotExist },
	})

	if _, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true}); err != nil {
		t.Fatalf("Apply yomi: %v", err)
	}
	cur, err := svc.CurrentID()
	if err != nil || cur != "yomi" {
		t.Fatalf("CurrentID after Apply = (%q, %v), want yomi", cur, err)
	}
	nextRep, err := svc.Apply(context.Background(), "next", theme.ApplyOptions{NoNotify: true})
	if err != nil || nextRep.ThemeID != "shiro" {
		t.Fatalf("Apply next = (%+v, %v), want shiro", nextRep, err)
	}
	prevRep, err := svc.Apply(context.Background(), "prev", theme.ApplyOptions{NoNotify: true})
	if err != nil || prevRep.ThemeID != "yomi" {
		t.Fatalf("Apply prev = (%+v, %v), want yomi", prevRep, err)
	}
}
