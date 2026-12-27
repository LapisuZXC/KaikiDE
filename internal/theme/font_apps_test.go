package theme_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func appFontsHome(t *testing.T, targetsJSON string) (home string) {
	t.Helper()
	home = t.TempDir()
	for _, rel := range []string{".config/kaiki", ".config/LearnHarness/data", ".config/fontconfig"} {
		if err := os.MkdirAll(filepath.Join(home, rel), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	setTargets(t, home, targetsJSON)
	return home
}

func setTargets(t *testing.T, home, targetsJSON string) {
	t.Helper()
	writeJSONFile(t, filepath.Join(home, ".config", "kaiki", "targets.json"), targetsJSON)
}

func applyYomi(t *testing.T, svc *theme.Service) theme.ApplyReport {
	t.Helper()
	rep, err := svc.Apply(context.Background(), "yomi", theme.ApplyOptions{NoNotify: true})
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	return rep
}

func appFontsConf(home string) string {
	return filepath.Join(home, ".config", "fontconfig", "conf.d", "98-kaiki-apps.conf")
}

func TestFontAppsGetTheThemesFont(t *testing.T) {
	t.Parallel()
	home := appFontsHome(t, `{"font_apps":[{"program":"Pritunl"},{"program":"A & B","ui":["Motiva <Sans>"],"mono":["Fira"]}]}`)
	svc := newAllAppsService(t, home)
	if rep := applyYomi(t, svc); rep.Failed != 0 {
		t.Fatalf("report = %+v", rep)
	}
	conf := readFileStr(t, appFontsConf(home))
	for _, want := range []string{
		"<string>Pritunl</string>", "<string>A &amp; B</string>", "<string>Segoe UI</string>", "<string>Consolas</string>",
		"<string>Motiva &lt;Sans&gt;</string>", "<string>Fira</string>", `<edit name="kaikifont" mode="delete"/>`,
	} {
		if !strings.Contains(conf, want) {
			t.Errorf("no %s in:\n%s", want, conf)
		}
	}

	// A font the theme uses must not be handed on to the other role.
	if _, err := svc.ApplyFonts(context.Background(), "", theme.FontConfig{UI: "Consolas", Mono: "Arial"}, theme.FontsReset{}); err != nil {
		t.Fatal(err)
	}
	conf = readFileStr(t, appFontsConf(home))
	if strings.Contains(conf, `<test qual="any" name="family"><string>Consolas</string>`) || strings.Contains(conf, `<test qual="any" name="family"><string>Arial</string>`) {
		t.Errorf("the theme's own fonts are replaced:\n%s", conf)
	}

	setTargets(t, home, `{}`)
	applyYomi(t, svc)
	if conf := readFileStr(t, appFontsConf(home)); strings.Contains(conf, "<match") {
		t.Errorf("rules left after the apps were removed:\n%s", conf)
	}
}

func TestWithoutFontAppsNoFileIsWritten(t *testing.T) {
	t.Parallel()
	home := appFontsHome(t, `{}`)
	applyYomi(t, newAllAppsService(t, home))
	if _, err := os.Stat(appFontsConf(home)); !os.IsNotExist(err) {
		t.Errorf("stat = %v, want no file", err)
	}
}

func TestBadFontAppIsReported(t *testing.T) {
	t.Parallel()
	for _, entry := range []string{`{"program":""}`, `{"program":"a\nb"}`, `{"program":"/usr/bin/x"}`, `{"program":"x","ui":[""]}`} {
		home := appFontsHome(t, `{"font_apps":[`+entry+`]}`)
		r := resultByName(t, applyYomi(t, newAllAppsService(t, home)), "fontconfig")
		if r.Status != "failed" || !strings.Contains(r.Error, "font_apps") {
			t.Errorf("%s: %+v, want a failure that names font_apps", entry, r)
		}
		// The theme's own fonts do not depend on the list.
		if _, err := os.Stat(filepath.Join(home, ".config", "fontconfig", "conf.d", "99-kaiki-theme.conf")); err != nil {
			t.Errorf("%s: %v", entry, err)
		}
	}
}

func TestLearnHarnessPluginFollowsTheFont(t *testing.T) {
	t.Parallel()
	home := appFontsHome(t, `{"builtin":{"learnharness":true}}`)
	svc := newAllAppsService(t, home)
	applyYomi(t, svc)
	dist := filepath.Join(home, ".config", "LearnHarness", "data", "plugins", "kaiki-font", "dist")
	for _, name := range []string{"manifest.json", "main.js", "backend.cjs"} {
		if readFileStr(t, filepath.Join(dist, name)) == "" {
			t.Errorf("%s is empty", name)
		}
	}
	if _, err := svc.ApplyFonts(context.Background(), "", theme.FontConfig{UI: "Monocraft"}, theme.FontsReset{}); err != nil {
		t.Fatal(err)
	}
	if css := readFileStr(t, filepath.Join(dist, "..", "data", "font.css")); !strings.Contains(css, `"Monocraft"`) {
		t.Errorf("font.css does not name the font:\n%s", css)
	}

	off := appFontsHome(t, `{}`)
	if r := resultByName(t, applyYomi(t, newAllAppsService(t, off)), "learnharness"); r.Status != "skipped" {
		t.Errorf("without the switch: %+v, want skipped", r)
	}
}

// telegramDesk is a session with Telegram running; it leaves /proc when told to.
type telegramDesk struct {
	fakeRunner
	fakeHypr
	proc    string
	stays   bool
	started []string
	windows []hypripc.ClientInfo
}

func (d *telegramDesk) Run(ctx context.Context, name string, args ...string) (string, string, error) {
	if name == "Telegram" && slices.Equal(args, []string{"-quit"}) && !d.stays {
		_ = os.RemoveAll(filepath.Join(d.proc, "4242"))
	}
	return d.fakeRunner.Run(ctx, name, args...)
}

func (d *telegramDesk) Exec(_ context.Context, cmd string) error {
	d.started = append(d.started, cmd)
	return nil
}

func (*telegramDesk) Monitors(context.Context) ([]hypripc.Monitor, error) { return nil, nil }

func (d *telegramDesk) ExecOn(_ context.Context, cmd, workspace string) error {
	d.started = append(d.started, cmd+" @ "+workspace)
	return nil
}

func (d *telegramDesk) Clients(context.Context) ([]hypripc.ClientInfo, error) {
	return d.windows, nil
}

func (d *telegramDesk) launch(t *testing.T) {
	t.Helper()
	dir := filepath.Join(d.proc, strconv.Itoa(4242))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "comm"), []byte("Telegram\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (d *telegramDesk) service(t *testing.T, home string) *theme.Service {
	t.Helper()
	return newWithBaseThemes(t, theme.Deps{
		HomeDir: home, ProcDir: d.proc, WaylandDisplay: "wayland-1", Hypr: d, Runner: d,
		LookPath: func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
	})
}

func TestTelegramRestartsOnlyForANewFont(t *testing.T) {
	t.Parallel()
	home := appFontsHome(t, `{"builtin":{"telegram-restart":true}}`)
	d := &telegramDesk{proc: t.TempDir()}
	d.launch(t)
	svc := d.service(t, home)
	setFont := func(family string) {
		t.Helper()
		if _, err := svc.ApplyFonts(context.Background(), "", theme.FontConfig{UI: family}, theme.FontsReset{}); err != nil {
			t.Fatal(err)
		}
	}

	applyYomi(t, svc)
	if want := []string{"Telegram -startintray"}; !slices.Equal(d.started, want) {
		t.Fatalf("started %v, want %v", d.started, want)
	}
	d.launch(t)
	applyYomi(t, svc)
	if len(d.started) != 1 {
		t.Errorf("restarted for the font it has: %v", d.started)
	}
	setFont("Monocraft")
	if len(d.started) != 2 {
		t.Errorf("not restarted for a new font: %v", d.started)
	}

	// Closed by the user: it stays closed, and finds the new font when opened.
	setFont("Inter")
	d.launch(t)
	applyYomi(t, svc)
	if len(d.started) != 2 {
		t.Errorf("started or restarted without need: %v", d.started)
	}
}

func TestTelegramComesBackWhereItsWindowWas(t *testing.T) {
	t.Parallel()
	for want, ws := range map[string]hypripc.Workspace{
		"Telegram @ 9":             {ID: 9, Name: "9"},
		"Telegram @ name:chat":     {ID: -1337, Name: "chat"},
		"Telegram @ special:magic": {ID: -98, Name: "special:magic"},
	} {
		d := &telegramDesk{proc: t.TempDir(), windows: []hypripc.ClientInfo{
			{PID: 7, Workspace: hypripc.Workspace{ID: 1, Name: "1"}},
			{PID: 4242, Workspace: ws},
		}}
		d.launch(t)
		applyYomi(t, d.service(t, appFontsHome(t, `{"builtin":{"telegram-restart":true}}`)))
		if !slices.Equal(d.started, []string{want}) {
			t.Errorf("started %v, want %q", d.started, want)
		}
	}
}

func TestTelegramIsLeftAloneByDefault(t *testing.T) {
	t.Parallel()
	d := &telegramDesk{proc: t.TempDir()}
	d.launch(t)
	applyYomi(t, d.service(t, appFontsHome(t, `{}`)))
	if len(d.started) != 0 || d.hasCall("Telegram") {
		t.Errorf("Telegram was touched: started %v", d.started)
	}
}
