package theme_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func programs(st theme.FontAppsStatus) []string {
	var out []string
	for _, a := range st.Apps {
		out = append(out, a.Program)
	}
	return out
}

func setFontApps(t *testing.T, svc *theme.Service, p theme.FontAppsPatch) theme.FontAppsStatus {
	t.Helper()
	st, err := svc.SetFontApps(context.Background(), p)
	if err != nil {
		t.Fatalf("SetFontApps(%+v): %v", p, err)
	}
	return st
}

func TestSetFontAppsKeepsTheRestOfTheFile(t *testing.T) {
	t.Parallel()
	home := appFontsHome(t, `{"mine":"a & b","builtin":{"obsidian":true},
		"targets":[{"name":"x","template":"x.tmpl","output":"~/x","extra":1}],
		"font_apps":[{"program":"Old","ui":["Its <Sans>"],"why":"note"}]}`)
	svc := newAllAppsService(t, home)

	st := setFontApps(t, svc, theme.FontAppsPatch{Add: "Pritunl"})
	if got := programs(st); !slices.Equal(got, []string{"Old", "Pritunl"}) {
		t.Errorf("apps = %v", got)
	}
	if conf := readFileStr(t, appFontsConf(home)); !strings.Contains(conf, "<string>Pritunl</string>") {
		t.Errorf("the rule is not in force:\n%s", conf)
	}
	on := true
	st = setFontApps(t, svc, theme.FontAppsPatch{Add: "Pritunl", LearnHarness: &on})
	if len(st.Apps) != 2 || !st.LearnHarness.On || !st.LearnHarness.Available || st.TelegramRestart.On {
		t.Errorf("status = %+v", st)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "LearnHarness", "data", "plugins", "kaiki-font", "dist", "main.js")); err != nil {
		t.Errorf("the plugin was not installed: %v", err)
	}
	raw := readFileStr(t, filepath.Join(home, ".config", "kaiki", "targets.json"))
	for _, want := range []string{`"mine": "a & b"`, `"obsidian": true`, `"extra": 1`, `"Its <Sans>"`, `"why": "note"`, `"learnharness": true`} {
		if !strings.Contains(raw, want) {
			t.Errorf("no %s in:\n%s", want, raw)
		}
	}
	compact := `{"font_apps":[{"program":"Old"},{"program":"Pritunl"}]}`
	setTargets(t, home, compact)
	setFontApps(t, svc, theme.FontAppsPatch{Add: "Pritunl", Remove: "None"})
	if got := readFileStr(t, filepath.Join(home, ".config", "kaiki", "targets.json")); got != compact {
		t.Errorf("a patch without a change rewrote the file: %s", got)
	}
	st = setFontApps(t, svc, theme.FontAppsPatch{Remove: "Old"})
	if got := programs(st); !slices.Equal(got, []string{"Pritunl"}) {
		t.Errorf("after the removal: %v", got)
	}
}

func TestSetFontAppsRefusesWhatItCannotSave(t *testing.T) {
	t.Parallel()
	home := appFontsHome(t, `{`)
	svc := newAllAppsService(t, home)
	if _, err := svc.SetFontApps(context.Background(), theme.FontAppsPatch{Add: "x"}); !errors.Is(err, theme.ErrInvalidTarget) {
		t.Errorf("a broken file: err = %v", err)
	}
	if got := readFileStr(t, filepath.Join(home, ".config", "kaiki", "targets.json")); got != `{` {
		t.Errorf("the broken file was replaced by %q", got)
	}
	if st := svc.FontApps(context.Background()); st.FileError == "" {
		t.Error("the broken file is not reported")
	}
	setTargets(t, home, `{}`)
	if _, err := svc.SetFontApps(context.Background(), theme.FontAppsPatch{Add: "/usr/bin/x"}); !errors.Is(err, theme.ErrInvalidTarget) {
		t.Errorf("a path: err = %v", err)
	}
}

func TestSetFontAppsWithoutAFile(t *testing.T) {
	t.Parallel()
	home := appFontsHome(t, `{}`)
	if err := os.Remove(filepath.Join(home, ".config", "kaiki", "targets.json")); err != nil {
		t.Fatal(err)
	}
	if st := setFontApps(t, newAllAppsService(t, home), theme.FontAppsPatch{Add: "x"}); len(st.Apps) != 1 {
		t.Errorf("status = %+v", st)
	}
}

// Turning the switch on must not itself close a Telegram that may be in a call.
func TestSwitchingTheRestartOnLeavesTelegramAlone(t *testing.T) {
	t.Parallel()
	d := &telegramDesk{proc: t.TempDir()}
	d.launch(t)
	on := true
	st := setFontApps(t, d.service(t, appFontsHome(t, `{}`)), theme.FontAppsPatch{TelegramRestart: &on})
	if !st.TelegramRestart.On || len(d.started) != 0 || d.hasCall("Telegram") {
		t.Errorf("status = %+v, started %v", st, d.started)
	}
}

func TestFontAppsOffersTheOpenPrograms(t *testing.T) {
	t.Parallel()
	d := &telegramDesk{proc: t.TempDir()}
	for pid, w := range map[int]struct{ exe, class string }{
		1: {"/usr/lib/electron39/electron", "obsidian"},
		2: {"/usr/lib/electron39/electron", "code"},
		3: {"/opt/steam/steam (deleted)", "steam"},
		4: {"/usr/lib/pritunl/Pritunl", "pritunl"}, // on the list already
		5: {"/usr/lib/chromium/chromium", "chromium"},
	} {
		dir := filepath.Join(d.proc, strconv.Itoa(pid))
		if err := os.Mkdir(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(w.exe, filepath.Join(dir, "exe")); err != nil {
			t.Fatal(err)
		}
		d.windows = append(d.windows, hypripc.ClientInfo{PID: pid, Class: w.class}, hypripc.ClientInfo{PID: pid, Class: w.class})
	}
	st := d.service(t, appFontsHome(t, `{"font_apps":[{"program":"Pritunl"}]}`)).FontApps(context.Background())
	if len(st.Open) != 2 || st.Open[0].Program != "electron" || !slices.Equal(st.Open[0].Windows, []string{"code", "obsidian"}) || st.Open[1].Program != "steam" {
		t.Errorf("open = %+v, want electron with both its apps, and steam", st.Open)
	}
}
