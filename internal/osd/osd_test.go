package osd_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/osd"
)

type fakeRunner struct {
	out   map[string]string
	fail  map[string]error
	calls []string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, string, error) {
	line := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, line)
	if err := f.fail[line]; err != nil {
		return "", "boom", err
	}
	return f.out[line], "", nil
}

func TestCommands(t *testing.T) {
	t.Parallel()
	cases := []struct {
		kind, action string
		apply, read  string
	}{
		{"volume", "up", "wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 5%+", "wpctl get-volume @DEFAULT_AUDIO_SINK@"},
		{"volume", "down", "wpctl set-volume @DEFAULT_AUDIO_SINK@ 5%-", "wpctl get-volume @DEFAULT_AUDIO_SINK@"},
		{"volume", "mute", "wpctl set-mute @DEFAULT_AUDIO_SINK@ toggle", "wpctl get-volume @DEFAULT_AUDIO_SINK@"},
		{"brightness", "up", "brightnessctl -m s 10%+", ""},
		{"brightness", "down", "brightnessctl -m s 10%-", ""},
	}
	for _, tc := range cases {
		apply, read, err := osd.Commands(osd.Kind(tc.kind), osd.Action(tc.action))
		if err != nil {
			t.Fatalf("Commands(%s, %s): %v", tc.kind, tc.action, err)
		}
		if got := strings.Join(apply, " "); got != tc.apply {
			t.Errorf("Commands(%s, %s) apply = %q, want %q", tc.kind, tc.action, got, tc.apply)
		}
		if got := strings.Join(read, " "); got != tc.read {
			t.Errorf("Commands(%s, %s) read = %q, want %q", tc.kind, tc.action, got, tc.read)
		}
	}
}

func TestCommandsRejectsUnknown(t *testing.T) {
	t.Parallel()
	for _, pair := range [][2]string{{"brightness", "mute"}, {"volume", "louder"}, {"mic", "up"}, {"", ""}} {
		if _, _, err := osd.Commands(osd.Kind(pair[0]), osd.Action(pair[1])); !errors.Is(err, osd.ErrUnknown) {
			t.Errorf("Commands(%q, %q) err = %v, want ErrUnknown", pair[0], pair[1], err)
		}
	}
}

func TestParseVolume(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in      string
		percent int
		muted   bool
	}{
		{"Volume: 0.45\n", 45, false},
		{"Volume: 0.45 [MUTED]\n", 45, true},
		{"Volume: 1.00", 100, false},
		{"Volume: 0.00 [MUTED]", 0, true},
		// wpctl allows boosting past 100% without -l; the level is reported as is.
		{"Volume: 1.25", 125, false},
		// Float noise must round, not truncate: 0.29 is 28.999… in binary.
		{"Volume: 0.29", 29, false},
	}
	for _, tc := range cases {
		lvl, err := osd.ParseVolume(tc.in)
		if err != nil {
			t.Fatalf("ParseVolume(%q): %v", tc.in, err)
		}
		if lvl.Kind != "volume" || lvl.Percent != tc.percent || lvl.Muted != tc.muted {
			t.Errorf("ParseVolume(%q) = %+v, want volume %d muted=%v", tc.in, lvl, tc.percent, tc.muted)
		}
	}
}

func TestParseVolumeRejectsGarbage(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"", "Volume:", "Volume: abc", "Mute: 0.4", "Volume: -0.1"} {
		if _, err := osd.ParseVolume(in); !errors.Is(err, osd.ErrParse) {
			t.Errorf("ParseVolume(%q) err = %v, want ErrParse", in, err)
		}
	}
}

func TestParseBrightness(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in      string
		percent int
	}{
		{"amdgpu_bl1,backlight,58982,90%,65535\n", 90},
		{"intel_backlight,backlight,0,0%,48000", 0},
		// brightnessctl prints one line per device it touched; the first one wins.
		{"a,backlight,10,10%,100\nb,backlight,50,50%,100\n", 10},
	}
	for _, tc := range cases {
		lvl, err := osd.ParseBrightness(tc.in)
		if err != nil {
			t.Fatalf("ParseBrightness(%q): %v", tc.in, err)
		}
		if lvl.Kind != "brightness" || lvl.Percent != tc.percent || lvl.Muted {
			t.Errorf("ParseBrightness(%q) = %+v, want brightness %d", tc.in, lvl, tc.percent)
		}
	}
}

func TestParseBrightnessRejectsGarbage(t *testing.T) {
	t.Parallel()
	for _, in := range []string{"", "a,backlight,10", "a,backlight,10,x%,100", "a,backlight,10,10,100", "a,backlight,10,-5%,100"} {
		if _, err := osd.ParseBrightness(in); !errors.Is(err, osd.ErrParse) {
			t.Errorf("ParseBrightness(%q) err = %v, want ErrParse", in, err)
		}
	}
}

func TestApplyVolumeRunsSetThenReads(t *testing.T) {
	t.Parallel()
	r := &fakeRunner{out: map[string]string{
		"wpctl get-volume @DEFAULT_AUDIO_SINK@": "Volume: 0.35 [MUTED]\n",
	}}
	lvl, err := osd.Service{Runner: r}.Apply(context.Background(), "volume", "mute")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if lvl != (osd.Level{Kind: "volume", Percent: 35, Muted: true}) {
		t.Errorf("Apply level = %+v", lvl)
	}
	want := []string{"wpctl set-mute @DEFAULT_AUDIO_SINK@ toggle", "wpctl get-volume @DEFAULT_AUDIO_SINK@"}
	if !slices.Equal(r.calls, want) {
		t.Errorf("calls = %q, want %q", r.calls, want)
	}
}

func TestApplyBrightnessReadsTheSetOutput(t *testing.T) {
	t.Parallel()
	r := &fakeRunner{out: map[string]string{
		"brightnessctl -m s 10%+": "amdgpu_bl1,backlight,32768,50%,65535\n",
	}}
	lvl, err := osd.Service{Runner: r}.Apply(context.Background(), "brightness", "up")
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if lvl != (osd.Level{Kind: "brightness", Percent: 50}) {
		t.Errorf("Apply level = %+v", lvl)
	}
	if len(r.calls) != 1 {
		t.Errorf("calls = %q, want one brightnessctl call", r.calls)
	}
}

func TestApplyFailures(t *testing.T) {
	t.Parallel()
	failSet := &fakeRunner{fail: map[string]error{"wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 5%+": errors.New("exit 1")}}
	if _, err := (osd.Service{Runner: failSet}).Apply(context.Background(), "volume", "up"); !errors.Is(err, osd.ErrCommand) {
		t.Errorf("failed set err = %v, want ErrCommand", err)
	}
	if len(failSet.calls) != 1 {
		t.Errorf("a failed set must not read the level; calls = %q", failSet.calls)
	}
	failRead := &fakeRunner{fail: map[string]error{"wpctl get-volume @DEFAULT_AUDIO_SINK@": errors.New("exit 1")}}
	if _, err := (osd.Service{Runner: failRead}).Apply(context.Background(), "volume", "down"); !errors.Is(err, osd.ErrCommand) {
		t.Errorf("failed read err = %v, want ErrCommand", err)
	}
	if _, err := (osd.Service{Runner: &fakeRunner{}}).Apply(context.Background(), "brightness", "mute"); !errors.Is(err, osd.ErrUnknown) {
		t.Errorf("brightness mute err = %v, want ErrUnknown", err)
	}
}

func TestShowArgs(t *testing.T) {
	t.Parallel()
	got := osd.ShowArgs(osd.Level{Kind: "volume", Percent: 35, Muted: true})
	want := []string{"ipc", "-c", "kaiki", "call", "osd", "level", "volume", "35", "true"}
	if !slices.Equal(got, want) {
		t.Errorf("ShowArgs = %q, want %q", got, want)
	}
}

// The size of a key press is a desktop setting; a step that is not set is the default.
func TestStepsSetTheSizeOfAKeyPress(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind, action string
		steps        osd.Steps
		apply        string
	}{
		{"volume", "up", osd.Steps{Volume: 2, Brightness: 25}, "wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 2%+"},
		{"volume", "down", osd.Steps{Volume: 2}, "wpctl set-volume @DEFAULT_AUDIO_SINK@ 2%-"},
		{"brightness", "up", osd.Steps{Volume: 2, Brightness: 25}, "brightnessctl -m s 25%+"},
		{"brightness", "down", osd.Steps{Volume: 2}, "brightnessctl -m s 10%-"},
		{"volume", "up", osd.Steps{}, "wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 5%+"},
	} {
		apply, _, err := osd.CommandsWith(osd.Kind(tc.kind), osd.Action(tc.action), tc.steps)
		if err != nil || strings.Join(apply, " ") != tc.apply {
			t.Errorf("CommandsWith(%s, %s, %+v) = (%q, %v), want %q", tc.kind, tc.action, tc.steps, strings.Join(apply, " "), err, tc.apply)
		}
	}

	r := &fakeRunner{out: map[string]string{"wpctl get-volume @DEFAULT_AUDIO_SINK@": "Volume: 0.42"}}
	if _, err := (osd.Service{Runner: r, Steps: osd.Steps{Volume: 2}}).Apply(context.Background(), "volume", "up"); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if !slices.Contains(r.calls, "wpctl set-volume --limit 1.0 @DEFAULT_AUDIO_SINK@ 2%+") {
		t.Errorf("calls = %v, want a 2%% step", r.calls)
	}
}
