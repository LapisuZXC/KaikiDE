package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const duskEyes = `"ui":{"launcher":"eyes"}`

func TestTheLauncherIsAThemesChoice(t *testing.T) {
	t.Parallel()
	svc := themesDir(t, map[string]string{
		"eyed":  `{` + duskEyes + `,` + duskColors + `}`,
		"plain": `{` + duskColors + `}`,
		"child": `{"extends":"eyed","label":"Mine"}`,
		"calm":  `{"extends":"eyed","ui":{"launcher":"rofi"}}`,
	})
	for id, want := range map[string]string{"eyed": "eyes", "plain": "rofi", "child": "eyes", "calm": "rofi"} {
		if got, err := svc.Load(id); err != nil || got.UI.Launcher != want {
			t.Errorf("%s: launcher %q, %v; want %q", id, got.UI.Launcher, err, want)
		}
	}
	if _, err := themesDir(t, map[string]string{"odd": `{"ui":{"launcher":"wofi"},` + duskColors + `}`}).Load("odd"); err == nil {
		t.Error("a theme with an unknown launcher loads")
	}
}

// The user's choice is for one theme, and ends where it says what the theme does.
func TestTheUsersLauncherIsPerTheme(t *testing.T) {
	t.Parallel()
	env := newUIEnv(t)
	set := func(id, launcher string) theme.UIStatus {
		t.Helper()
		st, err := env.svc.ApplyUI(context.Background(), id, theme.UIOverride{Launcher: launcher}, theme.UIReset{})
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	if st := set("kage", "eyes"); st.Values.Launcher != "eyes" || st.Defaults.Launcher != "rofi" {
		t.Errorf("kage = %+v over %+v, want eyes over rofi", st.Values, st.Defaults)
	}
	if got, err := env.svc.Load("kage"); err != nil || got.UI.Launcher != "eyes" {
		t.Errorf("kage loads with %q, %v", got.UI.Launcher, err)
	}
	if st := set("kage", "rofi"); len(st.Overridden) != 0 {
		t.Errorf("the theme's own launcher is kept as a change: %v", st.Overridden)
	}
	if _, err := env.svc.ApplyUI(context.Background(), "kage", theme.UIOverride{Launcher: "wofi"}, theme.UIReset{}); err == nil {
		t.Error("an unknown launcher is taken")
	}
}

// Installed from before the theme had a launcher, or from a newer copy than the bundle.
func TestImportBringsTheLauncherAndKeepsIt(t *testing.T) {
	for name, tc := range map[string]struct {
		bundled, installed string
		updated            bool
	}{
		"the bundle has it":       {`"ui":{"radius":9,"launcher":"eyes"},`, `"ui":{"radius":9},`, true},
		"and it is all of the ui": {duskEyes + `,`, ``, true},
		"the installed has it":    {``, duskEyes + `,`, false},
	} {
		env := newThemeBundle(t, `{"id":"dusk",`+tc.bundled+duskColors+`}`, nil)
		if err := os.MkdirAll(filepath.Dir(env.themeFile("dusk")), 0o750); err != nil {
			t.Fatal(err)
		}
		writeJSONFile(t, env.themeFile("dusk"), `{`+tc.installed+duskColors+`}`)
		if rep := env.mustImport(t, theme.ImportOptions{}); rep.Updated != tc.updated || rep.Overwritten {
			t.Errorf("%s: report = %+v, want updated %v", name, rep, tc.updated)
		}
		if got, err := env.svc.Load("dusk"); err != nil || got.UI.Launcher != "eyes" {
			t.Errorf("%s: launcher %q, %v", name, got.UI.Launcher, err)
		}
	}
}

func TestYomiOpensTheEyes(t *testing.T) {
	t.Parallel()
	if !strings.Contains(movedFile(t, "themes/yomi.json"), `"launcher": "eyes"`) {
		t.Error("the Yomi that comes with an upgrade opens rofi")
	}
}
