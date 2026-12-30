package app_test

import (
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/app"
)

// The desktop shows swarm then, so "style=gaze" alone would be a lie.
func TestAnimApplySaysWhyGazeIsNotShown(t *testing.T) {
	rep := anim.ApplyReport{Resolution: anim.Resolution{EffectiveEngine: anim.EngineHyprimate, GazeError: "disk full"}}
	var out strings.Builder
	app.FormatAnimApply(&out, rep)
	if !strings.Contains(out.String(), "disk full") || !strings.Contains(out.String(), "swarm") {
		t.Errorf("got %q", out.String())
	}
}
