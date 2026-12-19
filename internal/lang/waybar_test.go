package lang_test

import (
	"context"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
)

func TestWaybarModuleShowsTheActiveEntry(t *testing.T) {
	t.Parallel()

	svc := lang.NewService(lang.Deps{XKB: xkbUSRU(1), IM: fcitx("mozc", kbIM("us", "Keyboard - English (US)"), mozc())})
	st, err := svc.State(context.Background())
	if err != nil {
		t.Fatalf("State: %v", err)
	}
	got := lang.WaybarModule(st)
	want := lang.Module{
		Text:    "JP",
		Alt:     "im:mozc",
		Tooltip: "Mozc\nClick: choose · Scroll: switch",
		Class:   "fcitx5",
	}
	if got != want {
		t.Errorf("WaybarModule = %+v, want %+v", got, want)
	}
	if got := lang.WaybarModule(lang.State{}); got.Text != "--" || got.Class != "unavailable" {
		t.Errorf("empty WaybarModule = %+v, want -- unavailable", got)
	}
}
