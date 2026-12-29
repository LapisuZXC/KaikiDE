package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// A cursor theme that came with a bundle goes with the theme, so it is in the
// backup like the rest, with the links between its shapes.
func TestDeleteBacksUpTheCursorsItRemoves(t *testing.T) {
	home := t.TempDir()
	svc := newWithBaseThemes(t, theme.Deps{
		HomeDir:  home,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
		Runner:   &fakeFontRunner{},
	})
	arc := writeSyntheticTarGz(t, []tarEntrySpec{
		{name: "theme.json", body: `{"id":"imported-test","label":"Imported Test","cursor":"ImportedCursor","colors":{"bg0":"#0a0d16","accent1":"#4ff0e5"}}`},
		{name: "cursors/ImportedCursor/index.theme", body: "[Icon Theme]\nName=ImportedCursor\n"},
		{name: "cursors/ImportedCursor/cursors/left_ptr", body: string(solidCursor(2, 0xffffffff))},
	})
	if _, err := svc.Import(context.Background(), arc, theme.ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(home, ".local", "share", "icons", "ImportedCursor")
	if err := os.Symlink("left_ptr", filepath.Join(installed, "cursors", "arrow")); err != nil {
		t.Fatal(err)
	}

	rep, err := svc.Delete("imported-test", theme.DeleteOptions{})
	if err != nil || rep.RemovedCursors != 1 {
		t.Fatalf("Delete = %+v, %v; want one cursor theme removed", rep, err)
	}
	if _, err := os.Stat(installed); !os.IsNotExist(err) {
		t.Errorf("cursor theme still installed: %v", err)
	}
	kept := filepath.Join(rep.BackupPath, "cursors", "ImportedCursor")
	if got := readFileStr(t, filepath.Join(kept, "index.theme")); got != "[Icon Theme]\nName=ImportedCursor\n" {
		t.Errorf("index.theme in the backup = %q", got)
	}
	if got := readFileStr(t, filepath.Join(kept, "cursors", "left_ptr")); got != string(solidCursor(2, 0xffffffff)) {
		t.Errorf("left_ptr in the backup differs (%d bytes)", len(got))
	}
	if to, err := os.Readlink(filepath.Join(kept, "cursors", "arrow")); err != nil || to != "left_ptr" {
		t.Errorf("link in the backup = %q, %v; want left_ptr", to, err)
	}
}
