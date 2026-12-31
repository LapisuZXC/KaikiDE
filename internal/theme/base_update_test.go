package theme_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/configs"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func movedFile(t *testing.T, name string) string {
	t.Helper()
	raw, err := configs.Moved.ReadFile("moved/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// formerYomi is a machine that has the Yomi of 0.5.0 and imports today's.
func formerYomi(t *testing.T, installed string) packEnv {
	t.Helper()
	env := newThemeBundle(t, movedFile(t, "themes/yomi.json"), nil)
	if err := os.MkdirAll(strings.TrimSuffix(env.themeFile("yomi"), "/yomi.json"), 0o750); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, env.themeFile("yomi"), installed)
	return env
}

func yomiStyle(t *testing.T, env packEnv) string {
	t.Helper()
	got, err := env.svc.Load("yomi")
	if err != nil {
		t.Fatal(err)
	}
	return got.Anim.WindowStyle
}

// Nobody edited this copy, so an update must not refuse it as the user's own.
func TestImportUpdatesAnUneditedBaseTheme(t *testing.T) {
	former := strings.Replace(movedFile(t, "former/yomi.json"), "katana.png", "mine.png", 1)
	env := formerYomi(t, former)

	if rep := env.mustImport(t, theme.ImportOptions{DryRun: true}); !rep.Updated || yomiStyle(t, env) != "swarm" {
		t.Fatalf("dry run = %+v, style %s; want it reported and nothing written", rep, yomiStyle(t, env))
	}
	if rep := env.mustImport(t, theme.ImportOptions{}); !rep.Updated || rep.Overwritten {
		t.Fatalf("report = %+v, want updated, not overwritten", rep)
	}
	if got := yomiStyle(t, env); got != "gaze" {
		t.Errorf("style = %s, want gaze", got)
	}
	raw, err := os.ReadFile(env.themeFile("yomi"))
	if err != nil || !strings.Contains(string(raw), "mine.png") {
		t.Errorf("default wallpaper is gone (%v): %s", err, raw)
	}
	if rep := env.mustImport(t, theme.ImportOptions{}); rep.Updated || !rep.Kept {
		t.Errorf("second import = %+v, want nothing to update", rep)
	}
}

func TestImportLeavesAnEditedBaseThemeAlone(t *testing.T) {
	env := formerYomi(t, strings.Replace(movedFile(t, "former/yomi.json"), `"smooth"`, `"fast"`, 1))
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); !errors.Is(err, theme.ErrAlreadyExists) {
		t.Fatalf("err = %v, want ErrAlreadyExists", err)
	}
	if rep := env.mustImport(t, theme.ImportOptions{Keep: true}); rep.Updated || yomiStyle(t, env) != "swarm" {
		t.Errorf("--keep = %+v, style %s; want the user's version", rep, yomiStyle(t, env))
	}
}

// Someone else's theme of the same name is not an update.
func TestImportOfAnotherYomiIsRefused(t *testing.T) {
	env := formerYomi(t, movedFile(t, "former/yomi.json"))
	writeBundle(t, env.pack, strings.Replace(movedFile(t, "themes/yomi.json"), `"smooth"`, `"fast"`, 1), nil)
	if _, err := env.svc.Import(context.Background(), env.pack, theme.ImportOptions{}); !errors.Is(err, theme.ErrAlreadyExists) {
		t.Fatalf("err = %v, want ErrAlreadyExists", err)
	}
}
