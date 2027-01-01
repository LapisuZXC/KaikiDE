package desktop_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/origin"
)

type fakeRunner struct {
	mu    sync.Mutex
	calls []string
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, strings.Join(append([]string{name}, args...), " "))
	return "", "", nil
}

type env struct {
	svc      *desktop.Service
	runner   *fakeRunner
	file     string
	hypridle string
	cfgDir   string
}

func newEnv(t *testing.T, live bool) env {
	t.Helper()
	cfgDir := t.TempDir()
	runner := &fakeRunner{}
	return env{
		svc:      desktop.New(desktop.Deps{ConfigDir: cfgDir, Runner: runner, Live: live}),
		runner:   runner,
		file:     filepath.Join(cfgDir, "kaiki", "desktop.json"),
		hypridle: filepath.Join(cfgDir, "hypr", "hypridle.conf"),
		cfgDir:   cfgDir,
	}
}

func intPtr(v int) *int { return &v }

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStatusWithoutAFileIsTheDefaults(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)

	st := e.svc.Status()
	want := desktop.Settings{
		Style:    "kaiki",
		Launcher: "rofi",
		Idle:     desktop.Idle{Lock: 300, DPMS: 330, Suspend: 900},
		OSD:      desktop.OSD{Show: true, VolumeStep: 5, BrightnessStep: 10, TimeoutMS: 1500},
	}
	if st.Values != want || st.Defaults != want || len(st.Overridden) != 0 || st.FileError != "" || st.File != e.file {
		t.Errorf("status = %+v, want the defaults from %s", st, e.file)
	}
	if st.Hypridle.Path != e.hypridle || st.Hypridle.ManagedBy != "" {
		t.Errorf("hypridle = %+v, want KaikiDE's file at %s", st.Hypridle, e.hypridle)
	}
	if st.Limits.Idle != (desktop.Range{Min: 30, Max: 86400}) || st.Limits.Step != (desktop.Range{Min: 1, Max: 50}) || st.Limits.TimeoutMS != (desktop.Range{Min: 300, Max: 10000}) {
		t.Errorf("limits = %+v", st.Limits)
	}
}

// One field per request; the file holds only what differs from the defaults.
func TestSetMergesPatchesAndWritesHypridle(t *testing.T) {
	t.Parallel()
	e := newEnv(t, true)
	ctx := context.Background()

	if _, err := e.svc.Set(ctx, desktop.Patch{OSD: desktop.OSDPatch{VolumeStep: intPtr(5)}}, nil); err != nil {
		t.Fatalf("Set the default: %v", err)
	}
	if _, err := os.Stat(e.file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a patch that changes nothing wrote desktop.json (stat err = %v)", err)
	}
	if _, err := os.Stat(e.hypridle); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an OSD change wrote hypridle.conf (stat err = %v)", err)
	}

	mustSet := func(p desktop.Patch, reset ...string) desktop.Status {
		t.Helper()
		st, err := e.svc.Set(ctx, p, reset)
		if err != nil {
			t.Fatalf("Set(%+v, %v): %v", p, reset, err)
		}
		return st
	}
	mustSet(desktop.Patch{OSD: desktop.OSDPatch{VolumeStep: intPtr(2)}})
	mustSet(desktop.Patch{OSD: desktop.OSDPatch{TimeoutMS: intPtr(3000)}})
	if len(e.runner.calls) != 0 {
		t.Errorf("an OSD change restarted something: %v", e.runner.calls)
	}
	mustSet(desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(600)}})
	st := mustSet(desktop.Patch{Idle: desktop.IdlePatch{Suspend: intPtr(0)}})
	want := desktop.Settings{
		Style:    "kaiki",
		Launcher: "rofi",
		Idle:     desktop.Idle{Lock: 600, DPMS: 330, Suspend: 0},
		OSD:      desktop.OSD{Show: true, VolumeStep: 2, BrightnessStep: 10, TimeoutMS: 3000},
	}
	if st.Values != want || !slices.Equal(st.Overridden, []string{"idle.lock", "idle.suspend", "osd.volume_step", "osd.timeout_ms"}) {
		t.Errorf("after four patches = %+v (overridden %v), want %+v", st.Values, st.Overridden, want)
	}
	conf := read(t, e.hypridle)
	if !strings.Contains(conf, "timeout = 600\n    on-timeout = loginctl lock-session") || !strings.Contains(conf, "timeout = 330\n") || strings.Contains(conf, "systemctl suspend") {
		t.Errorf("hypridle.conf does not follow the settings:\n%s", conf)
	}
	// hypridle reads its config once, at start.
	if !slices.Equal(e.runner.calls, []string{"systemctl --user try-restart hypridle.service", "systemctl --user try-restart hypridle.service"}) {
		t.Errorf("runner calls = %v, want one hypridle restart per idle change", e.runner.calls)
	}

	st = mustSet(desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(300)}}, "osd.volume_step")
	if st.Values.Idle.Lock != 300 || st.Values.OSD.VolumeStep != 5 || !slices.Equal(st.Overridden, []string{"idle.suspend", "osd.timeout_ms"}) {
		t.Errorf("after a default and a reset = %+v (overridden %v)", st.Values, st.Overridden)
	}
	if raw := read(t, e.file); strings.Contains(raw, "lock") || strings.Contains(raw, "volume_step") || !strings.Contains(raw, `"suspend": 0`) {
		t.Errorf("desktop.json keeps a default or lost the suspend switch:\n%s", raw)
	}
	st = mustSet(desktop.Patch{}, "idle.suspend", "osd.timeout_ms")
	if st.Values != st.Defaults {
		t.Errorf("after resetting the rest = %+v", st.Values)
	}
}

func TestSetRejectsBadValuesBeforeWriting(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	ctx := context.Background()

	for name, tc := range map[string]struct {
		patch desktop.Patch
		reset []string
	}{
		"lock under 30 s":      {patch: desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(5)}}},
		"negative suspend":     {patch: desktop.Patch{Idle: desktop.IdlePatch{Suspend: intPtr(-1)}}},
		"screen off after 2 d": {patch: desktop.Patch{Idle: desktop.IdlePatch{DPMS: intPtr(172800)}}},
		"volume step 0":        {patch: desktop.Patch{OSD: desktop.OSDPatch{VolumeStep: intPtr(0)}}},
		"brightness step 80":   {patch: desktop.Patch{OSD: desktop.OSDPatch{BrightnessStep: intPtr(80)}}},
		"osd for 50 ms":        {patch: desktop.Patch{OSD: desktop.OSDPatch{TimeoutMS: intPtr(50)}}},
		"unknown reset":        {reset: []string{"idle.hibernate"}},
		"good step, bad lock":  {patch: desktop.Patch{OSD: desktop.OSDPatch{VolumeStep: intPtr(2)}, Idle: desktop.IdlePatch{Lock: intPtr(5)}}},
	} {
		if _, err := e.svc.Set(ctx, tc.patch, tc.reset); !errors.Is(err, desktop.ErrInvalidValue) {
			t.Errorf("%s: err = %v, want ErrInvalidValue", name, err)
		}
	}
	if _, err := os.Stat(e.file); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a refused patch wrote desktop.json (stat err = %v)", err)
	}
}

// A file that does not parse or holds a value out of range is an error, stays
// as the user left it, and the desktop runs on the defaults meanwhile.
func TestBrokenFileIsAnErrorAndIsNotOverwritten(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	ctx := context.Background()

	for _, broken := range []string{
		`{"idle": {"lock": 600},}`,
		``,
		`{"osd": {"volume_step": 900}}`,
		`{"idle": {"lock": "soon"}}`,
	} {
		write(t, e.file, broken)
		_, err := e.svc.Set(ctx, desktop.Patch{OSD: desktop.OSDPatch{BrightnessStep: intPtr(5)}}, nil)
		if !errors.Is(err, desktop.ErrInvalidFile) || !strings.Contains(err.Error(), "desktop.json") {
			t.Errorf("Set over %q: err = %v, want ErrInvalidFile naming the file", broken, err)
		}
		if got := read(t, e.file); got != broken {
			t.Errorf("broken desktop.json was rewritten: %q -> %q", broken, got)
		}
		st := e.svc.Status()
		if st.Values != st.Defaults || !strings.Contains(st.FileError, "desktop.json") {
			t.Errorf("Status over %q = %+v, want the defaults and the file's error", broken, st)
		}
		if got, err := e.svc.Settings(); got != st.Defaults || err == nil {
			t.Errorf("Settings over %q = (%+v, %v), want the defaults and an error", broken, got, err)
		}
	}
}

// A hypridle.conf the user wrote is theirs: the idle rows are read-only and
// the file is never touched. The OSD half still works.
func TestUserWrittenHypridleIsLeftAlone(t *testing.T) {
	t.Parallel()
	e := newEnv(t, true)
	ctx := context.Background()
	const own = "listener {\n    timeout = 42\n    on-timeout = mylock\n}\n"
	write(t, e.hypridle, own)

	if st := e.svc.Status(); st.Hypridle.ManagedBy != e.hypridle {
		t.Errorf("hypridle = %+v, want managed by the user's %s", st.Hypridle, e.hypridle)
	}
	_, err := e.svc.Set(ctx, desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(600)}, OSD: desktop.OSDPatch{VolumeStep: intPtr(2)}}, nil)
	if !errors.Is(err, desktop.ErrUserManaged) || !strings.Contains(err.Error(), e.hypridle) {
		t.Errorf("idle change over a user's hypridle.conf: err = %v, want ErrUserManaged naming it", err)
	}
	if _, err := e.svc.Set(ctx, desktop.Patch{}, []string{"idle.lock"}); !errors.Is(err, desktop.ErrUserManaged) {
		t.Errorf("idle reset over a user's hypridle.conf: err = %v, want ErrUserManaged", err)
	}
	if _, statErr := os.Stat(e.file); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("a refused idle change saved its OSD half (stat err = %v)", statErr)
	}
	if _, err := e.svc.Set(ctx, desktop.Patch{OSD: desktop.OSDPatch{VolumeStep: intPtr(2)}}, nil); err != nil {
		t.Errorf("OSD change beside a user's hypridle.conf: %v", err)
	}
	if got := read(t, e.hypridle); got != own || len(e.runner.calls) != 0 {
		t.Errorf("the user's hypridle.conf was touched (%q) or hypridle restarted (%v)", got, e.runner.calls)
	}
}

// Before desktop.json the only way to change a timeout was to edit the
// generated file. Such an edit is kept as a backup before the first rewrite.
func TestHandEditedGeneratedHypridleIsBackedUpOnce(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	ctx := context.Background()
	const edited = "# Auto-generated by kaiki deploy. Safe to edit or override via ~/.config/kaiki/templates/hypridle.conf.tmpl.\n\nlistener {\n    timeout = 1234\n}\n"
	write(t, e.hypridle, edited)

	st, err := e.svc.Set(ctx, desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(600)}}, nil)
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	backup := e.hypridle + ".kaiki-backup"
	if st.Hypridle.Backup != backup || read(t, backup) != edited {
		t.Errorf("backup = %q, want the edited file kept at %s", st.Hypridle.Backup, backup)
	}
	if conf := read(t, e.hypridle); !strings.Contains(conf, "timeout = 600\n") || strings.Contains(conf, "1234") {
		t.Errorf("hypridle.conf after the change:\n%s", conf)
	}
	// The file is now what KaikiDE wrote: the next change needs no backup.
	st, err = e.svc.Set(ctx, desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(900)}}, nil)
	if err != nil || st.Hypridle.Backup != "" {
		t.Errorf("second change = (backup %q, %v), want none", st.Hypridle.Backup, err)
	}
	if _, err := os.Stat(backup + ".1"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a second backup was made (stat err = %v)", err)
	}
}

// Without a session there is no hypridle to restart: the file is written and
// read at the next login.
func TestSetOutsideASessionDoesNotRestartHypridle(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	if _, err := e.svc.Set(context.Background(), desktop.Patch{Idle: desktop.IdlePatch{DPMS: intPtr(60)}}, nil); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if len(e.runner.calls) != 0 {
		t.Errorf("runner calls = %v, want none", e.runner.calls)
	}
	if conf := read(t, e.hypridle); !strings.Contains(conf, "timeout = 60\n    on-timeout = hyprctl dispatch 'hl.dsp.dpms({ action = \"off\" })'") {
		t.Errorf("hypridle.conf:\n%s", conf)
	}
}

// The file an earlier release generated, with its old header and nobody's
// edits, is KaikiDE's own: replacing it needs no backup.
func TestUneditedFileOfAnEarlierReleaseNeedsNoBackup(t *testing.T) {
	t.Parallel()
	const body = `
general {
    lock_cmd = pidof hyprlock || hyprlock
    before_sleep_cmd = loginctl lock-session
    after_sleep_cmd = hyprctl dispatch 'hl.dsp.dpms({ action = "on" })'
    inhibit_sleep = 2
}

listener {
    timeout = 300
    on-timeout = loginctl lock-session
}

listener {
    timeout = 330
    on-timeout = hyprctl dispatch 'hl.dsp.dpms({ action = "off" })'
    on-resume = hyprctl dispatch 'hl.dsp.dpms({ action = "on" })'
}

listener {
    timeout = 900
    on-timeout = systemctl suspend
}
`
	// The header was one line in 0.2 and two lines after.
	for name, header := range map[string]string{
		"0.2": "# Auto-generated by kaiki deploy. Safe to edit or override via ~/.config/kaiki/templates/hypridle.conf.tmpl.\n",
		"two lines": "# Auto-generated by kaiki deploy. While this line is here, `kaiki deploy apply` rewrites the file.\n" +
			"# To keep your edits, delete the line above, or put your version in ~/.config/kaiki/templates/hypridle.conf.tmpl.\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t, false)
			write(t, e.hypridle, header+body)
			st, err := e.svc.Set(context.Background(), desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(600)}}, nil)
			if err != nil || st.Hypridle.Backup != "" {
				t.Errorf("Set over an unedited legacy file = (backup %q, %v), want no backup", st.Hypridle.Backup, err)
			}
			if _, err := os.Stat(e.hypridle + ".kaiki-backup"); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a backup of KaikiDE's own file was made (stat err = %v)", err)
			}
		})
	}
}

// A template of the user's that does not render refuses the change whole:
// desktop.json must not say 600 while hypridle still runs on 300.
func TestBrokenTemplateRefusesTheIdleChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	write(t, filepath.Join(e.cfgDir, "kaiki", "templates", "hypridle.conf.tmpl"), "listener { timeout = {{ .Idle.Nope }} }\n")
	_, err := e.svc.Set(context.Background(), desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(600)}}, nil)
	if err == nil || !strings.Contains(err.Error(), "hypridle.conf.tmpl") {
		t.Errorf("Set with a broken template: err = %v, want one naming the template", err)
	}
	if _, statErr := os.Stat(e.file); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("a refused idle change was saved (stat err = %v)", statErr)
	}
}

// The status says where each value comes from, in the words of
// `kaiki config explain`. An idle time a file of the user's decides has no
// source here: the value KaikiDE holds for it is not the one in force.
func TestStatusNamesTheSourceOfEveryField(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	st, err := e.svc.Set(context.Background(), desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(600)}, OSD: desktop.OSDPatch{VolumeStep: intPtr(2)}}, nil)
	if err != nil {
		t.Fatalf("Set: %v", err)
	}
	mine, def := origin.Source{Layer: origin.User, File: e.file}, origin.Source{Layer: origin.Default}
	want := origin.Sources{
		"style": def, "idle.lock": mine, "idle.dpms": def, "idle.suspend": def,
		"osd.volume_step": mine, "osd.brightness_step": def, "osd.timeout_ms": def, "osd.show": def, "launcher": def,
	}
	if !reflect.DeepEqual(st.Sources, want) {
		t.Errorf("sources = %+v, want %+v", st.Sources, want)
	}

	write(t, e.hypridle, "listener {\n    timeout = 42\n}\n")
	want = origin.Sources{"style": def, "osd.volume_step": mine, "osd.brightness_step": def, "osd.timeout_ms": def, "osd.show": def, "launcher": def}
	if got := e.svc.Status().Sources; !reflect.DeepEqual(got, want) {
		t.Errorf("sources with the user's hypridle.conf = %+v, want %+v", got, want)
	}
}

// kaikid and a `kaiki desktop set` run without it each read, change and write
// the whole file; under one lock neither drops the other's field.
func TestConcurrentWritersKeepEachOthersFields(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	patches := []desktop.Patch{
		{Idle: desktop.IdlePatch{Lock: intPtr(600)}},
		{Idle: desktop.IdlePatch{DPMS: intPtr(700)}},
		{Idle: desktop.IdlePatch{Suspend: intPtr(1800)}},
		{OSD: desktop.OSDPatch{VolumeStep: intPtr(2)}},
		{OSD: desktop.OSDPatch{BrightnessStep: intPtr(3)}},
		{OSD: desktop.OSDPatch{TimeoutMS: intPtr(4000)}},
	}
	errs := make(chan error, len(patches))
	for _, p := range patches {
		go func() {
			_, err := e.svc.Set(context.Background(), p, nil)
			errs <- err
		}()
	}
	for range patches {
		if err := <-errs; err != nil {
			t.Fatalf("Set: %v", err)
		}
	}
	st := e.svc.Status()
	want := desktop.Settings{
		Style:    "kaiki",
		Launcher: "rofi",
		Idle:     desktop.Idle{Lock: 600, DPMS: 700, Suspend: 1800},
		OSD:      desktop.OSD{Show: true, VolumeStep: 2, BrightnessStep: 3, TimeoutMS: 4000},
	}
	if st.Values != want {
		t.Errorf("after six writers = %+v, want every field", st.Values)
	}
	// hypridle.conf is written under the same lock, so it is the last
	// writer's and agrees with desktop.json.
	conf := read(t, e.hypridle)
	for _, line := range []string{"timeout = 600\n", "timeout = 700\n", "timeout = 1800\n"} {
		if !strings.Contains(conf, line) {
			t.Errorf("hypridle.conf lacks %q:\n%s", line, conf)
		}
	}
}

// systemctl is given a deadline: a user manager that does not answer must
// not hold the settings lock, and the hub's reply, forever.
func TestHypridleRestartHasADeadline(t *testing.T) {
	t.Parallel()
	cfgDir := t.TempDir()
	runner := &deadlineRunner{}
	svc := desktop.New(desktop.Deps{ConfigDir: cfgDir, Runner: runner, Live: true})
	if _, err := svc.Set(context.Background(), desktop.Patch{Idle: desktop.IdlePatch{Lock: intPtr(600)}}, nil); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if !runner.hadDeadline {
		t.Error("systemctl ran without a deadline")
	}
}

type deadlineRunner struct{ hadDeadline bool }

func (r *deadlineRunner) Run(ctx context.Context, _ string, _ ...string) (string, string, error) {
	_, r.hadDeadline = ctx.Deadline()
	return "", "", nil
}

func strPtr(v string) *string { return &v }

// Kaiki picked by hand is kept in the file although it is the default:
// without a pick the notification layout decides the style.
func TestStyleChosenOverDerivedOverDefault(t *testing.T) {
	t.Parallel()
	cfgDir := t.TempDir()
	file := filepath.Join(cfgDir, "kaiki", "desktop.json")
	derived := ""
	svc := desktop.New(desktop.Deps{ConfigDir: cfgDir, DerivedStyle: func() (string, string) { return derived, "/c/notifications.json" }})
	check := func(when, style string, src origin.Source, overridden ...string) {
		t.Helper()
		st := svc.Status()
		if st.Values.Style != style || st.Sources["style"] != src || !slices.Equal(st.Overridden, append([]string{}, overridden...)) {
			t.Errorf("%s: style %q from %+v, overridden %v; want %q from %+v, %v", when, st.Values.Style, st.Sources["style"], st.Overridden, style, src, overridden)
		}
	}
	set := func(style string, reset ...string) {
		t.Helper()
		var p desktop.Patch
		if style != "" {
			p.Style = strPtr(style)
		}
		if _, err := svc.Set(context.Background(), p, reset); err != nil {
			t.Fatal(err)
		}
	}
	mine := origin.Source{Layer: origin.User, File: file}

	check("nothing chosen", "kaiki", origin.Source{Layer: origin.Default})
	derived = "plain"
	check("derived", "plain", origin.Source{Layer: origin.User, File: "/c/notifications.json"})
	set("kaiki")
	check("kaiki chosen over a derived plain", "kaiki", mine, "style")
	set("", "style")
	check("reset", "plain", origin.Source{Layer: origin.User, File: "/c/notifications.json"})
	derived = ""
	set("plain")
	check("plain chosen", "plain", mine, "style")

	if _, err := svc.Set(context.Background(), desktop.Patch{Style: strPtr("grid")}, nil); !errors.Is(err, desktop.ErrInvalidValue) {
		t.Errorf("an unknown style = %v, want ErrInvalidValue", err)
	}
	write(t, file, `{"style": "grid"}`)
	if st := svc.Status(); st.Values.Style != "kaiki" || st.FileError == "" || svc.ChosenStyle() != "" {
		t.Errorf("a broken file: %+v, want the default style and the error", st)
	}
}

// A newer KaikiDE, or the user, put them there.
func TestSetKeepsTheKeysItDoesNotKnow(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	if err := os.MkdirAll(filepath.Dir(e.file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.file, []byte(`{"new": [1, 2], "osd": {"volume_step": 3, "colour": "red"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Set(context.Background(), desktop.Patch{OSD: desktop.OSDPatch{VolumeStep: intPtr(7)}}, nil); err != nil {
		t.Fatal(err)
	}
	var got struct {
		New []int
		OSD map[string]any
	}
	if err := json.Unmarshal([]byte(read(t, e.file)), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.New) != 2 || got.OSD["colour"] != "red" || got.OSD["volume_step"] != 7.0 {
		t.Errorf("desktop.json = %s", read(t, e.file))
	}
}

func TestShowIsKeptOnlyWhenOff(t *testing.T) {
	t.Parallel()
	e := newEnv(t, false)
	off, on := false, true
	st, err := e.svc.Set(context.Background(), desktop.Patch{OSD: desktop.OSDPatch{Show: &off}}, nil)
	if err != nil || st.Values.OSD.Show || !slices.Equal(st.Overridden, []string{"osd.show"}) || st.Sources["osd.show"].File != e.file {
		t.Fatalf("off = %+v %v", st, err)
	}
	if got := read(t, e.file); !strings.Contains(got, `"show": false`) {
		t.Errorf("desktop.json:\n%s", got)
	}
	st, err = e.svc.Set(context.Background(), desktop.Patch{OSD: desktop.OSDPatch{Show: &on}}, nil)
	if err != nil || !st.Values.OSD.Show || len(st.Overridden) != 0 {
		t.Errorf("on again = %+v %v", st, err)
	}
	if _, err := e.svc.Set(context.Background(), desktop.Patch{OSD: desktop.OSDPatch{Show: &off}}, nil); err != nil {
		t.Fatal(err)
	}
	if st, err = e.svc.Set(context.Background(), desktop.Patch{}, []string{"osd.show"}); err != nil || !st.Values.OSD.Show {
		t.Errorf("reset = %+v %v", st, err)
	}
}

func TestLauncherIsChosenAndReset(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	svc := desktop.New(desktop.Deps{ConfigDir: dir})
	if got := svc.Status(); got.Values.Launcher != "rofi" || !slices.Equal(got.Launchers, []string{"rofi", "eyes"}) {
		t.Fatalf("without a file: launcher %q of %v, want rofi of [rofi eyes]", got.Values.Launcher, got.Launchers)
	}

	eyes := "eyes"
	st, err := svc.Set(context.Background(), desktop.Patch{Launcher: &eyes}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st.Values.Launcher != "eyes" || !slices.Contains(st.Overridden, "launcher") || st.Sources["launcher"].Layer != origin.User {
		t.Errorf("after choosing eyes: %q, overridden %v, source %+v", st.Values.Launcher, st.Overridden, st.Sources["launcher"])
	}

	// The default is not stored, whichever way one returns to it.
	rofi := "rofi"
	if st, err = svc.Set(context.Background(), desktop.Patch{Launcher: &rofi}, nil); err != nil || slices.Contains(st.Overridden, "launcher") {
		t.Errorf("after choosing rofi: overridden %v, err %v", st.Overridden, err)
	}
	if _, err = svc.Set(context.Background(), desktop.Patch{Launcher: &eyes}, nil); err != nil {
		t.Fatal(err)
	}
	if st, err = svc.Set(context.Background(), desktop.Patch{}, []string{"launcher"}); err != nil || st.Values.Launcher != "rofi" {
		t.Errorf("after a reset: %q, err %v", st.Values.Launcher, err)
	}

	wofi := "wofi"
	if _, err = svc.Set(context.Background(), desktop.Patch{Launcher: &wofi}, nil); !errors.Is(err, desktop.ErrInvalidValue) {
		t.Errorf("an unknown launcher: err %v, want ErrInvalidValue", err)
	}
}
