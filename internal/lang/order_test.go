package lang_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
)

func ids(st lang.State) []string {
	var out []string
	for _, e := range st.Entries {
		out = append(out, e.ID)
	}
	return out
}

func TestTheOrderSortsTheMenu(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ order, want []string }{
		"none":            {nil, []string{"xkb:us", "xkb:ru", "im:mozc"}},
		"whole":           {[]string{"xkb:ru", "xkb:us", "im:mozc"}, []string{"xkb:ru", "xkb:us", "im:mozc"}},
		"unnamed go last": {[]string{"im:mozc"}, []string{"im:mozc", "xkb:us", "xkb:ru"}},
		"absent skipped":  {[]string{"xkb:de", "xkb:ru"}, []string{"xkb:ru", "xkb:us", "im:mozc"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			svc := lang.NewService(lang.Deps{
				XKB: xkbUSRU(1), IM: fcitx("keyboard-us", kbIM("us", "English"), mozc()),
				Order: func() lang.Order { return lang.Order{Order: tc.order} },
			})
			st, err := svc.State(context.Background())
			if err != nil || !slices.Equal(ids(st), tc.want) {
				t.Fatalf("ids = %v, %v; want %v", ids(st), err, tc.want)
			}
			if cur, _ := st.Current(); cur.ID != "xkb:ru" {
				t.Errorf("active = %q, want xkb:ru whatever the order", cur.ID)
			}
		})
	}
}

// The switch goes by the layout's own index, not by its place in the menu.
func TestAStepFollowsTheOrder(t *testing.T) {
	t.Parallel()
	xkb := xkbUSRU(1)
	svc := lang.NewService(lang.Deps{
		XKB: xkb, IM: fcitx("keyboard-us", kbIM("us", "English"), mozc()),
		Order: func() lang.Order { return lang.Order{Order: []string{"xkb:ru", "xkb:us", "im:mozc"}} },
	})
	st, err := svc.Step(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if cur, _ := st.Current(); cur.ID != "xkb:us" || !slices.Equal(xkb.switched, []int{0}) {
		t.Errorf("now %q, switched %v; want xkb:us by index 0", cur.ID, xkb.switched)
	}
	if back, err := svc.PlanStep(context.Background(), -1); err != nil || back.ID != "im:mozc" {
		t.Errorf("step back = %+v, %v; want im:mozc", back, err)
	}
}

func TestParseOrder(t *testing.T) {
	t.Parallel()
	o, err := lang.ParseOrder([]byte(`{"order": ["xkb:ru(phonetic)", "im:mozc"]}`))
	if err != nil || !slices.Equal(o.Order, []string{"xkb:ru(phonetic)", "im:mozc"}) {
		t.Errorf("order = %v, %v", o, err)
	}
	for _, raw := range []string{`{`, `{"order": ["ru"]}`, `{"order": ["xkb:"]}`, `{"order": ["im:mozc", "im:mozc"]}`} {
		if _, err := lang.ParseOrder([]byte(raw)); !errors.Is(err, lang.ErrInvalidOrder) {
			t.Errorf("ParseOrder(%s) = %v, want ErrInvalidOrder", raw, err)
		}
	}
}

func TestMissingNamesWhatIsNotThere(t *testing.T) {
	t.Parallel()
	st, err := lang.NewService(lang.Deps{XKB: xkbUSRU(0)}).State(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := (lang.Order{Order: []string{"xkb:ru", "im:mozc"}}).Missing(st); !slices.Equal(got, []string{"im:mozc"}) {
		t.Errorf("missing = %v, want im:mozc", got)
	}
}
