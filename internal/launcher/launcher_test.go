package launcher_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/launcher"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

type fakeHypr struct {
	ran     []string
	clients []hypripc.ClientInfo
}

func (h *fakeHypr) Exec(_ context.Context, cmd string) error { h.ran = append(h.ran, cmd); return nil }
func (h *fakeHypr) Clients(context.Context) ([]hypripc.ClientInfo, error) {
	return h.clients, nil
}

type desk struct {
	t             *testing.T
	user, system  string
	config        string
	hypr          *fakeHypr
	locale        string
	missingTryExe string
}

func newDesk(t *testing.T) *desk {
	t.Helper()
	dir := t.TempDir()
	return &desk{t: t, user: filepath.Join(dir, "user"), system: filepath.Join(dir, "system"), config: filepath.Join(dir, "launcher.json"), hypr: &fakeHypr{}}
}

func (d *desk) service() *launcher.Service {
	return launcher.New(launcher.Deps{
		DataDirs: []string{d.user, d.system}, ConfigFile: d.config, Locale: d.locale, Desktops: []string{"Hyprland"}, Hypr: d.hypr,
		LookPath: func(name string) (string, error) {
			if name == d.missingTryExe {
				return "", os.ErrNotExist
			}
			return name, nil
		},
	})
}

func (d *desk) write(path, text string) {
	d.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		d.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		d.t.Fatal(err)
	}
}

// app installs an entry; body is added to a valid one and may repeat its keys.
func (d *desk) app(dir, file, name, body string) {
	d.t.Helper()
	d.write(filepath.Join(dir, "applications", file), "[Desktop Entry]\nType=Application\nName="+name+"\nExec=run-"+strings.ToLower(name)+"\n"+body+"\n[Desktop Action new]\nName=Not this\nExec=nor-this\n")
}

func (d *desk) list() launcher.List {
	d.t.Helper()
	l, err := d.service().List()
	if err != nil {
		d.t.Fatal(err)
	}
	return l
}

func ids(l launcher.List) []string {
	out := []string{}
	for _, a := range l.Apps {
		out = append(out, a.ID)
	}
	return out
}

func wantIDs(t *testing.T, l launcher.List, want ...string) {
	t.Helper()
	if got := ids(l); !slices.Equal(got, want) {
		t.Errorf("applications = %v, want %v", got, want)
	}
}

func TestListShowsWhatBelongsInAMenu(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	d.missingTryExe = "gone"
	d.app(d.system, "shown.desktop", "Shown", "")
	d.app(d.system, "kde/nested.desktop", "Nested", "")
	d.app(d.system, "nodisplay.desktop", "A", "NoDisplay=true")
	d.app(d.system, "hidden.desktop", "B", "Hidden=true")
	d.app(d.system, "link.desktop", "C", "Type=Link")
	d.app(d.system, "gnome.desktop", "D", "OnlyShowIn=GNOME;Unity;")
	d.app(d.system, "nothere.desktop", "E", "NotShowIn=KDE;Hyprland;")
	d.app(d.system, "tryexec.desktop", "F", "TryExec=gone")
	d.app(d.system, "noexec.desktop", "G", "Exec=")
	d.app(d.system, "quote.desktop", "H", `Exec=sh -c "open`)
	d.write(filepath.Join(d.system, "applications", "mimeinfo.cache"), "[MIME Cache]\n")
	// The user's own entry of the same id wins, also when it only hides.
	d.app(d.system, "mine.desktop", "System", "")
	d.app(d.user, "mine.desktop", "Mine", "")
	d.app(d.system, "off.desktop", "Off", "")
	d.app(d.user, "off.desktop", "Off", "NoDisplay=true")

	l := d.list()
	wantIDs(t, l, "mine", "kde-nested", "shown")
	if l.Apps[0].Name != "Mine" || l.Problem != "" {
		t.Errorf("first = %+v, problem %q", l.Apps[0], l.Problem)
	}
}

func TestListWithoutAnyApplication(t *testing.T) {
	t.Parallel()

	l := newDesk(t).list()
	if l.Apps == nil || len(l.Apps) != 0 || len(l.Lines) == 0 {
		t.Errorf("list = %+v, want no applications and the built-in lines", l)
	}
}

func TestApplicationsFolderMayBeALink(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	kept := filepath.Join(t.TempDir(), "dotfiles")
	d.app(kept, "linked.desktop", "Linked", "")
	if err := os.MkdirAll(d.user, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(kept, "applications"), filepath.Join(d.user, "applications")); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, d.list(), "linked")
}

func TestOrderIsByKindThenByTheUser(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	d.app(d.system, "zeta.desktop", "Zeta", "")
	d.app(d.system, "alpha.desktop", "alpha", "")
	d.app(d.system, "web.desktop", "Web", "Categories=Network;WebBrowser;")
	d.app(d.system, "term.desktop", "Term", "Categories=System;TerminalEmulator;")
	d.app(d.system, "files.desktop", "Files", "Categories=System;FileManager;")
	wantIDs(t, d.list(), "web", "term", "files", "alpha", "zeta")

	d.write(d.config, `{"first": ["zeta", "not-installed", "files"], "hidden": ["alpha"]}`)
	wantIDs(t, d.list(), "zeta", "files", "web", "term")
}

func TestNamesFollowTheLocaleAndBothLanguagesAreSearched(t *testing.T) {
	t.Parallel()

	const body = "Name[ru]=Файлы\nName[ru_UA]=Файли\nGenericName=File Manager\nKeywords=folder;disk;\nKeywords[ru]=папка;"
	for locale, want := range map[string]string{"": "Files", "C.UTF-8": "Files", "de_DE.UTF-8": "Files", "ru_RU.UTF-8": "Файлы", "ru_UA.UTF-8": "Файли"} {
		d := newDesk(t)
		d.locale = locale
		d.app(d.system, "files.desktop", "Files", body)
		a := d.list().Apps[0]
		if a.Name != want {
			t.Errorf("%q: name %q, want %q", locale, a.Name, want)
		}
		for _, word := range []string{"files", "file manager", "folder", "run-files"} {
			if !strings.Contains(a.Words, word) {
				t.Errorf("%q: %q is not searched in %q", locale, word, a.Words)
			}
		}
		if strings.HasPrefix(locale, "ru") != strings.Contains(a.Words, "папка") {
			t.Errorf("%q: words %q", locale, a.Words)
		}
	}
}

func TestLaunchRunsTheEntryAsTheShellReadsIt(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ body, want string }{
		"plain":             {"Exec=firefox", "exec firefox"},
		"files and urls":    {"Exec=app --new %U -x %f", "exec app --new -x"},
		"code in an option": {"Exec=app --uri=%u", "exec app --uri="},
		"percent and name":  {"Exec=app 100%% %c", "exec app 100% Tool"},
		"icon":              {"Icon=pic\nExec=app %i", "exec app --icon pic"},
		"no icon":           {"Exec=app %i", "exec app"},
		"quotes":            {`Exec="/opt/My App/run" "a \\$b" ""`, `exec '/opt/My App/run' 'a $b' ''`},
		"nothing runs":      {"Exec=app ; rm -rf /tmp/x $(id) \\\\'q", `exec app ';' rm -rf /tmp/x '$(id)' ''\''q'`},
		"folder":            {"Exec=game\nPath=/opt/A Game", "cd '/opt/A Game' && exec game"},
		"terminal":          {"Exec=htop\nTerminal=true", "exec kitty htop"},
	} {
		d := newDesk(t)
		d.app(d.system, "tool.desktop", "Tool", tc.body)
		if err := d.service().Launch(context.Background(), "tool"); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if !slices.Equal(d.hypr.ran, []string{tc.want}) {
			t.Errorf("%s: ran %q, want %q", name, d.hypr.ran, tc.want)
		}
	}
}

func TestLaunchSaysThatAProgramIsGone(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	d.missingTryExe = "/opt/gone/run"
	d.app(d.system, "gone.desktop", "Gone", "Exec=/opt/gone/run %U")
	if err := d.service().Launch(context.Background(), "gone"); !errors.Is(err, launcher.ErrNoProgram) || len(d.hypr.ran) != 0 {
		t.Errorf("Launch = %v, ran %q; want ErrNoProgram and nothing", err, d.hypr.ran)
	}
}

func TestLaunchRefusesWhatIsNotInTheMenu(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	d.app(d.system, "secret.desktop", "Secret", "NoDisplay=true")
	for _, id := range []string{"", "secret", "../secret", "rm -rf /"} {
		if err := d.service().Launch(context.Background(), id); !errors.Is(err, launcher.ErrNoApp) {
			t.Errorf("Launch(%q) = %v, want ErrNoApp", id, err)
		}
	}
	if len(d.hypr.ran) != 0 {
		t.Errorf("ran %q", d.hypr.ran)
	}
}

func TestMarks(t *testing.T) {
	t.Parallel()

	drawn, used, err := launcher.MarkNames()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range used {
		if !slices.Contains(drawn, name) {
			t.Errorf("no drawing of %q", name)
		}
	}

	d := newDesk(t)
	d.app(d.system, "org.mozilla.firefox.desktop", "Firefox", "Categories=Network;WebBrowser;")
	d.app(d.system, "other-browser.desktop", "Other", "Categories=Network;WebBrowser;")
	d.app(d.system, "third-browser.desktop", "Third", "Categories=Network;WebBrowser;")
	d.app(d.system, "nothing.desktop", "Unknown", "")
	own := `["###########","...........","...........","...........","...........","...........","...........","...........","...........","...........","..........#"]`
	d.write(d.config, `{"marks": {"third-browser": "fox", "nothing": `+own+`}}`)
	apps := map[string]launcher.Mark{}
	for _, a := range d.list().Apps {
		apps[a.ID] = a.Mark
	}
	if apps["org.mozilla.firefox"] != apps["third-browser"] {
		t.Error("a mark chosen by name is not the one of that name")
	}
	if apps["org.mozilla.firefox"] == apps["other-browser"] {
		t.Error("a browser nobody drew has the mark of Firefox")
	}
	if apps["nothing"] != (launcher.Mark{0: 0x7ff, 10: 1}) {
		t.Errorf("own drawing = %v", apps["nothing"])
	}
}

func TestLinesAreTheUsersWhenGiven(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	d.write(d.config, `{"lines": [{"weight": 3, "lines": ["Что тебе нужно?"]}, {"lines": ["Кому это нужно?"]}]}`)
	got := d.list().Lines
	if len(got) != 2 || got[0].Weight != 3 || got[0].Lines[0] != "Что тебе нужно?" || got[1].Weight != 1 {
		t.Errorf("lines = %+v", got)
	}
}

func TestABrokenFileIsReportedAndTheLauncherStillOpens(t *testing.T) {
	t.Parallel()

	for name, text := range map[string]string{
		"syntax":       `{"first": [}`,
		"unknown mark": `{"marks": {"a": "unicorn"}}`,
		"short mark":   `{"marks": {"a": ["#"]}}`,
		"mark of 5":    `{"marks": {"a": 5}}`,
		"weight":       `{"lines": [{"weight": -1, "lines": ["x"]}]}`,
		"no line":      `{"lines": [{"weight": 1, "lines": []}]}`,
	} {
		d := newDesk(t)
		d.app(d.system, "a.desktop", "A", "")
		d.write(d.config, text)
		l := d.list()
		if len(l.Apps) != 1 || len(l.Lines) == 0 || !strings.Contains(l.Problem, d.config) {
			t.Errorf("%s: list = %+v", name, l)
		}
		if err := d.service().CheckConfig(); !errors.Is(err, launcher.ErrInvalidFile) {
			t.Errorf("%s: CheckConfig = %v", name, err)
		}
	}
}

func TestWindow(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	d.hypr.clients = []hypripc.ClientInfo{{Address: "0xa1", At: [2]int{10, 20}, Size: [2]int{300, 400}, Workspace: hypripc.Workspace{ID: 2}}}
	if w, err := d.service().Window(context.Background(), "0xa1"); err != nil || w != (launcher.Window{X: 10, Y: 20, Width: 300, Height: 400, Workspace: 2}) {
		t.Errorf("window = %+v, %v", w, err)
	}
	if _, err := d.service().Window(context.Background(), "0xb2"); !errors.Is(err, launcher.ErrNoWindow) {
		t.Errorf("a window that is not open: %v", err)
	}
}

// Forms the specification does not have but files in the wild do.
func TestLaunchReadsTheQuotingOfTheShell(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	d.app(d.system, "wine.desktop", "Wine", `Exec=env WINEPREFIX="/w/.wine" wine C:\\\\Start\\ Menu\\\\Foo.lnk`)
	d.app(d.system, "single.desktop", "Single", `Exec=sh -c 'echo hi there'`)
	d.app(d.system, "quoted.desktop", "Quoted", `Exec=app "C:\\\\Files\\\\x" "a\\"b\\$c"`)
	d.app(d.system, "where.desktop", "Where", `Exec=start %k`)
	d.app(d.system, "org.bus.App.desktop", "Bus", "Exec=\nDBusActivatable=true")
	for id, want := range map[string]string{
		"wine":        `exec env WINEPREFIX=/w/.wine wine 'C:\Start Menu\Foo.lnk'`,
		"single":      `exec sh -c 'echo hi there'`,
		"quoted":      `exec app 'C:\Files\x' 'a"b$c'`,
		"where":       "exec start " + filepath.Join(d.system, "applications", "where.desktop"),
		"org.bus.App": "exec gapplication launch org.bus.App",
	} {
		d.hypr.ran = nil
		if err := d.service().Launch(context.Background(), id); err != nil || !slices.Equal(d.hypr.ran, []string{want}) {
			t.Errorf("%s ran %q, %v; want %q", id, d.hypr.ran, err, want)
		}
	}
}

func TestLinkedSubfoldersAreRead(t *testing.T) {
	t.Parallel()

	d := newDesk(t)
	kept := filepath.Join(t.TempDir(), "kept")
	d.app(kept, "tool.desktop", "Tool", "")
	d.app(d.user, "own.desktop", "Own", "")
	apps := filepath.Join(d.user, "applications")
	for link, to := range map[string]string{"sub": filepath.Join(kept, "applications"), "loop": apps} {
		if err := os.Symlink(to, filepath.Join(apps, link)); err != nil {
			t.Fatal(err)
		}
	}
	// A folder with a link beside it keeps its name, whichever comes first.
	d.app(d.user, "kde/real.desktop", "Real", "")
	for _, link := range []string{"alias", "zalias"} {
		if err := os.Symlink(filepath.Join(apps, "kde"), filepath.Join(apps, link)); err != nil {
			t.Fatal(err)
		}
	}
	d.app(filepath.Dir(d.user), "stranger.desktop", "Stranger", "")
	if err := os.Symlink(filepath.Dir(d.user), filepath.Join(apps, "up")); err != nil {
		t.Fatal(err)
	}
	wantIDs(t, d.list(), "own", "kde-real", "sub-tool")
}

func TestAnEmptyMarkIsAnError(t *testing.T) {
	t.Parallel()

	for _, mark := range []string{`""`, `null`, `[]`} {
		d := newDesk(t)
		d.write(d.config, `{"marks":{"a":`+mark+`}}`)
		if err := d.service().CheckConfig(); !errors.Is(err, launcher.ErrInvalidFile) {
			t.Errorf("mark %s: %v, want ErrInvalidFile", mark, err)
		}
	}
}
