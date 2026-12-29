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

// themeAnimSync brings a theme's animations into the reload its switch makes
// anyway: Hyprland takes about a quarter of a second to read its config, and
// reading it once for the colors and once for the animations doubled that.
type themeAnimSync struct {
	run  func(context.Context, theme.ResolvedTheme) (anim.ApplyReport, error)
	rep  anim.ApplyReport
	err  error
	done bool
}

// beforeReload is a switch's theme.ApplyOptions.SyncHypr.
func (s *themeAnimSync) beforeReload(ctx context.Context, t theme.ResolvedTheme) bool {
	s.rep, s.err = s.run(ctx, t)
	s.done = true
	return s.err == nil && s.rep.Reloaded
}

// finish returns what became of the animations. It syncs them now when the
// switch had no Hyprland to reload: the user turned that part off, or it failed
// before its file was written.
func (s *themeAnimSync) finish(ctx context.Context, t theme.ResolvedTheme) (anim.ApplyReport, error) {
	if !s.done {
		s.beforeReload(ctx, t)
	}
	return s.rep, s.err
}

// forgetThemeAnim and forgetThemeClock drop what the user saved for a deleted theme.
func forgetThemeAnim(svc *anim.Service, themeID string) {
	_ = carrySettings("anim.json", func() error { return svc.RemoveThemeOverride(themeID) })
}

func forgetThemeClock(mgr *overlay.Manager, themeID string) {
	_ = carrySettings("overlay.json", func() error { return mgr.RemoveThemeOverride(themeID) })
}
