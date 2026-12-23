package app

import (
	"context"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/overlay"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// overlayStatus is the `v1/overlay.status` reply: overlay.json's config with
// the layer each clock field comes from.
type overlayStatus struct {
	overlay.Config
	Sources origin.Sources `json:"sources,omitempty"`
}

// activeThemeStyle loads the active theme and the theme file behind each of
// its style fields. ok is false when there is no theme to ask: a status then
// goes out without sources, which is better than sources that guess.
func activeThemeStyle(themes *theme.Service) (resolved theme.ResolvedTheme, src origin.Sources, ok bool) {
	id, err := themes.CurrentID()
	if err != nil {
		return theme.ResolvedTheme{}, nil, false
	}
	if resolved, err = themes.Load(id); err != nil {
		return theme.ResolvedTheme{}, nil, false
	}
	if src, err = themes.FieldSources(id); err != nil {
		return theme.ResolvedTheme{}, nil, false
	}
	return resolved, src, true
}

// animStatusWithSources is the `v1/anim.status` reply. kaikid and the CLI
// without kaikid both build it here, so they cannot disagree.
func animStatusWithSources(ctx context.Context, anims *anim.Service, themes *theme.Service) (anim.StatusReport, error) {
	st, err := anims.Status(ctx)
	if err != nil {
		return anim.StatusReport{}, err
	}
	if resolved, themeSrc, ok := activeThemeStyle(themes); ok {
		// The status has already read anim.json, so an error here is a race
		// with an edit; the next status has the sources again.
		st.Sources, _ = anims.Sources(resolved.ID, animPresetFromTheme(resolved.Anim), themeSrc.Sub("anim"))
	}
	return st, nil
}

// overlayStatusWithSources is the `v1/overlay.status` reply. mgr must
// already know the active theme's clock look.
func overlayStatusWithSources(mgr *overlay.Manager, themes *theme.Service) (overlayStatus, error) {
	cfg, err := mgr.Config()
	if err != nil {
		return overlayStatus{}, err
	}
	st := overlayStatus{Config: cfg}
	if resolved, themeSrc, ok := activeThemeStyle(themes); ok {
		st.Sources, _ = mgr.Sources(resolved.ID, themeSrc.Sub("clock"))
	}
	return st, nil
}
