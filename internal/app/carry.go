package app

import (
	"context"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// carrySettings runs rewrite, which brings the settings file ~/.config/kaiki/name
// in line with something else the user did. Rollback of a pack then does not
// take the result for an edit of that file (writeguard.Guard.Carry).
func carrySettings(name string, rewrite func() error) error {
	guard := writeguard.New(filepath.Join(kaikiStateDir(), "written.json"), nil)
	return guard.Carry(filepath.Join(kaikiConfigRoot(), "kaiki", name), rewrite)
}

func syncThemeClock(mgr *overlay.Manager, t theme.ResolvedTheme) (cfg overlay.Config, err error) {
	err = carrySettings("overlay.json", func() (err error) {
		cfg, err = mgr.ApplyThemePreset(t.ID, clockPresetFromTheme(t.Clock))
		return err
	})
	return cfg, err
}

func syncThemeAnim(ctx context.Context, svc *anim.Service, t theme.ResolvedTheme) (rep anim.ApplyReport, err error) {
	err = carrySettings("anim.json", func() (err error) {
		rep, err = svc.ApplyThemePreset(ctx, t.ID, animPresetFromTheme(t.Anim), anim.ApplyOptions{Quiet: true})
		return err
	})
	return rep, err
}

// forgetThemeAnim and forgetThemeClock drop what the user saved for a deleted theme.
func forgetThemeAnim(svc *anim.Service, themeID string) {
	_ = carrySettings("anim.json", func() error { return svc.RemoveThemeOverride(themeID) })
}

func forgetThemeClock(mgr *overlay.Manager, themeID string) {
	_ = carrySettings("overlay.json", func() error { return mgr.RemoveThemeOverride(themeID) })
}
