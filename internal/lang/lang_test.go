package lang_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

var errDown = errors.New("down")

type fakeXKB struct {
	kbs      []hypripc.Keyboard
	err      error
	switched []int
}

func (f *fakeXKB) Keyboards(context.Context) ([]hypripc.Keyboard, error) { return f.kbs, f.err }

func (f *fakeXKB) SwitchXKBLayout(_ context.Context, i int) error {
	f.switched = append(f.switched, i)
	return nil
}

type fakeIM struct {
	group dbus.FcitxGroup
	err   error
	set   []string
}

func (f *fakeIM) FcitxGroup(context.Context) (dbus.FcitxGroup, error) { return f.group, f.err }

func (f *fakeIM) FcitxSetInputMethod(_ context.Context, name string) error {
	f.set = append(f.set, name)
	return nil
}

const evdevSnippet = `! model
  pc105           Generic 105-key PC

! layout
  us              English (US)
  ru              Russian
  jp              Japanese

! variant
  phonetic        ru: Russian (phonetic)
  dvorak          us: English (Dvorak)

! option
  grp                  Switching to another layout
`

func names() map[string]string {
	return lang.ParseLayoutNames(strings.NewReader(evdevSnippet))
}

func xkbUSRU(active int) *fakeXKB {
	return &fakeXKB{kbs: []hypripc.Keyboard{
		{Name: "power-button", Layout: "us", ActiveLayoutIndex: 0},
		{Name: "virtual", Layout: "us,ru", Variant: ",", ActiveLayoutIndex: active, Main: true},
	}}
}

func kbIM(code, title string) dbus.FcitxInputMethod {
	return dbus.FcitxInputMethod{Name: "keyboard-" + code, Title: title, Label: code, Language: code, Addon: "keyboard"}
}

func mozc() dbus.FcitxInputMethod {
	return dbus.FcitxInputMethod{Name: "mozc", Title: "Mozc", Label: "あ", Language: "ja", Addon: "mozc"}
}

func fcitx(current string, methods ...dbus.FcitxInputMethod) *fakeIM {
	return &fakeIM{group: dbus.FcitxGroup{Name: "Default", Current: current, DefaultLayout: "us", Methods: methods}}
}

type row struct {
	ID, Label, Name string
	Active          bool
}

func rows(st lang.State) []row {
	out := make([]row, 0, len(st.Entries))
	for _, e := range st.Entries {
		out = append(out, row{e.ID, e.Label, e.Name, e.Active})
	}
	return out
}

func TestStateMergesXKBLayoutsWithFcitxMethods(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		xkb    *fakeXKB
		im     *fakeIM
		source string
		want   []row
	}{
		{
			name: "xkb switches EN and RU, fcitx adds Japanese", xkb: xkbUSRU(1),
			im: fcitx("keyboard-us", kbIM("us", "Keyboard - English (US)"), mozc()), source: "fcitx5",
			want: []row{{"xkb:us", "EN", "English (US)", false}, {"xkb:ru", "RU", "Russian", true}, {"im:mozc", "JP", "Mozc", false}},
		},
		{
			name: "an active fcitx engine wins over the xkb layout", xkb: xkbUSRU(1),
			im: fcitx("mozc", kbIM("us", "Keyboard - English (US)"), mozc()), source: "fcitx5",
			want: []row{{"xkb:us", "EN", "English (US)", false}, {"xkb:ru", "RU", "Russian", false}, {"im:mozc", "JP", "Mozc", true}},
		},
		{
			name: "fcitx keyboard layouts xkb lacks get their own rows", xkb: &fakeXKB{kbs: []hypripc.Keyboard{{Layout: "us", Main: true}}},
			im: fcitx("keyboard-ru", kbIM("us", "Keyboard - English (US)"), kbIM("ru", "Keyboard - Russian"), mozc()), source: "fcitx5",
			want: []row{{"xkb:us", "EN", "English (US)", false}, {"im:keyboard-ru", "RU", "Keyboard - Russian", true}, {"im:mozc", "JP", "Mozc", false}},
		},
		{
			name: "without fcitx the xkb layouts remain", xkb: xkbUSRU(0), im: &fakeIM{err: errDown}, source: "xkb",
			want: []row{{"xkb:us", "EN", "English (US)", true}, {"xkb:ru", "RU", "Russian", false}},
		},
		{
			name: "variants keep their own names", xkb: &fakeXKB{kbs: []hypripc.Keyboard{{Layout: "us,ru", Variant: ",phonetic", ActiveLayoutIndex: 1, Main: true}}},
			im: &fakeIM{err: errDown}, source: "xkb",
			want: []row{{"xkb:us", "EN", "English (US)", false}, {"xkb:ru(phonetic)", "RU", "Russian (phonetic)", true}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc := lang.NewService(lang.Deps{XKB: tc.xkb, IM: tc.im, LayoutNames: names()})
			st, err := svc.State(context.Background())
			if err != nil {
				t.Fatalf("State: %v", err)
			}
			if st.Source != tc.source || !reflect.DeepEqual(rows(st), tc.want) {
				t.Errorf("State = %s %+v\nwant %s %+v", st.Source, rows(st), tc.source, tc.want)
			}
		})
	}
}

func TestStateWithoutAnySource(t *testing.T) {
	t.Parallel()

	svc := lang.NewService(lang.Deps{XKB: &fakeXKB{err: errDown}, IM: &fakeIM{err: errDown}})
	if _, err := svc.State(context.Background()); !errors.Is(err, lang.ErrUnavailable) {
		t.Errorf("err = %v, want ErrUnavailable", err)
	}
	if _, err := lang.NewService(lang.Deps{}).State(context.Background()); !errors.Is(err, lang.ErrUnavailable) {
		t.Errorf("no deps err = %v, want ErrUnavailable", err)
	}
}

func TestSetSwitchesBothSourcesAsNeeded(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name         string
		active       int
		current, id  string
		wantSet      []string
		wantSwitched []int
	}{
		{"Japanese leaves Russian for the layout mozc expects", 1, "keyboard-us", "im:mozc", []string{"mozc"}, []int{0}},
		{"Russian leaves mozc for a keyboard method", 0, "mozc", "xkb:ru", []string{"keyboard-us"}, []int{1}},
		{"an xkb layout under a keyboard method needs only xkb", 0, "keyboard-us", "xkb:ru", nil, []int{1}},
		{"the active entry changes nothing", 1, "keyboard-us", "xkb:ru", nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			xkb, im := xkbUSRU(tc.active), fcitx(tc.current, kbIM("us", "Keyboard - English (US)"), mozc())
			st, err := lang.NewService(lang.Deps{XKB: xkb, IM: im}).Set(context.Background(), tc.id)
			if err != nil {
				t.Fatalf("Set(%s): %v", tc.id, err)
			}
			if !reflect.DeepEqual(im.set, tc.wantSet) || !reflect.DeepEqual(xkb.switched, tc.wantSwitched) {
				t.Errorf("fcitx set %q xkb switched %v, want %q %v", im.set, xkb.switched, tc.wantSet, tc.wantSwitched)
			}
			if cur, ok := st.Current(); !ok || cur.ID != tc.id {
				t.Errorf("current after Set = %+v, want %s", cur, tc.id)
			}
		})
	}
}

func TestSetWithoutFcitxAndUnknownIDs(t *testing.T) {
	t.Parallel()

	xkb := xkbUSRU(0)
	svc := lang.NewService(lang.Deps{XKB: xkb, IM: &fakeIM{err: errDown}})
	if _, err := svc.Set(context.Background(), "xkb:ru"); err != nil || !reflect.DeepEqual(xkb.switched, []int{1}) {
		t.Errorf("Set(xkb:ru) = %v, switched %v", err, xkb.switched)
	}
	if _, err := svc.Set(context.Background(), "im:mozc"); !errors.Is(err, lang.ErrUnknownEntry) {
		t.Errorf("Set(im:mozc) err = %v, want ErrUnknownEntry", err)
	}
}

func TestStepCyclesThroughEntries(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		delta int
		want  string
	}{{1, "im:mozc"}, {-1, "xkb:us"}, {2, "xkb:us"}} {
		svc := lang.NewService(lang.Deps{XKB: xkbUSRU(1), IM: fcitx("keyboard-us", kbIM("us", "Keyboard - English (US)"), mozc())})
		st, err := svc.Step(context.Background(), tc.delta)
		if err != nil {
			t.Fatalf("Step(%d): %v", tc.delta, err)
		}
		if cur, _ := st.Current(); cur.ID != tc.want {
			t.Errorf("Step(%d) current = %s, want %s", tc.delta, cur.ID, tc.want)
		}
	}
}

func TestParseLayoutNames(t *testing.T) {
	t.Parallel()

	got := names()
	want := map[string]string{
		"us": "English (US)", "ru": "Russian", "jp": "Japanese",
		"ru(phonetic)": "Russian (phonetic)", "us(dvorak)": "English (Dvorak)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseLayoutNames = %v, want %v", got, want)
	}
}

func TestPlanChangesNothing(t *testing.T) {
	t.Parallel()

	xkb, im := xkbUSRU(1), fcitx("keyboard-us", kbIM("us", "Keyboard - English (US)"), mozc())
	svc := lang.NewService(lang.Deps{XKB: xkb, IM: im})
	p, err := svc.Plan(context.Background(), "im:mozc")
	if err != nil || p != (lang.Plan{ID: "im:mozc", InputMethod: "mozc", Layout: 0}) {
		t.Errorf("Plan(im:mozc) = %+v, %v", p, err)
	}
	p, err = svc.PlanStep(context.Background(), -1)
	if err != nil || p != (lang.Plan{ID: "xkb:us", Layout: 0}) {
		t.Errorf("PlanStep(-1) = %+v, %v", p, err)
	}
	if len(im.set) != 0 || len(xkb.switched) != 0 {
		t.Errorf("a plan switched: fcitx %q xkb %v", im.set, xkb.switched)
	}
}
