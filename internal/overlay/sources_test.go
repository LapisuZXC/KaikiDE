package overlay_test

import (
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
)

func TestManagerSourcesFollowTheLayerThatSetEachField(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	mgr := overlay.NewManager(overlay.Deps{HomeDir: home})
	kage := overlay.ClockPreset{Style: overlay.StyleEditorial, Position: overlay.PosTopCenter}
	themeSrc := origin.Sources{
		"style":    {Layer: origin.Theme, Theme: "kage"},
		"position": {Layer: origin.Theme, Theme: "base"},
	}
	def := origin.Source{Layer: origin.Default}
	mgr.ApplyThemeClockDefaults(kage.Style, kage.Position, "")

	// Without overlay.json the clock wears the theme's look.
	got, err := mgr.Sources("kage", themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	want := origin.Sources{
		"clock.enabled":  def,
		"clock.style":    themeSrc["style"],
		"clock.position": themeSrc["position"],
		"clock.size":     def,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sources without a file = %+v, want %+v", got, want)
	}

	// Hiding the clock is a global choice, not a look saved for the theme.
	if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Enabled: boolPtr(false)}}); err != nil {
		t.Fatalf("Update(enabled): %v", err)
	}
	got, err = mgr.Sources("kage", themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	file := overlayFile(home)
	want["clock.enabled"] = origin.Source{Layer: origin.User, File: file}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sources with the clock hidden = %+v, want %+v", got, want)
	}

	// A look chosen in the hub is saved for the theme whole, but only the
	// field that differs from the theme's look is the user's.
	if _, err := mgr.Update("kage", overlay.Patch{Clock: overlay.ClockPreset{Size: overlay.SizeL}}); err != nil {
		t.Fatalf("Update(size): %v", err)
	}
	got, err = mgr.Sources("kage", themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	want["clock.size"] = origin.Source{Layer: origin.UserTheme, Theme: "kage", File: file}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sources with a saved look = %+v, want %+v", got, want)
	}

	if _, err := mgr.ResetThemeOverride("kage", kage); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	got, err = mgr.Sources("kage", themeSrc)
	if err != nil {
		t.Fatalf("Sources: %v", err)
	}
	if got["clock.style"] != themeSrc["style"] || got["clock.size"] != def || got["clock.enabled"].Layer != origin.User {
		t.Errorf("sources after reset = %+v, want the theme's look and the clock still hidden by the user", got)
	}
}
