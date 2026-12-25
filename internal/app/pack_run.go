package app

import (
	"context"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// What the kaiki pack commands and kaikid share: planning a switch or a removal
// of a pack, doing it, and bringing the session in line. `tell` lets the shell
// know: a command asks kaikid to, and kaikid, which would wait for itself,
// publishes the event.

func switchPack(ctx context.Context, svc *deploy.Service, opts deploy.SwitchOptions, stderr io.Writer, tell func(context.Context)) (rep deploy.SwitchReport, err error) {
	reloadBarIfChanged(func() int {
		rep, err = svc.SwitchPack(ctx, opts)
		if !opts.DryRun {
			// Also after a failure: some files may have been switched before it.
			refreshAfterPack(ctx, rep.Actions, stderr, tell)
		}
		return 0
	})
	return rep, err
}

func removePack(ctx context.Context, svc *deploy.Service, opts deploy.RemoveOptions, stderr io.Writer, tell func(context.Context)) (rep deploy.RemoveReport, err error) {
	theme := activeThemeID() // its file may be gone afterwards
	reloadBarIfChanged(func() int {
		rep, err = svc.RemovePack(ctx, opts)
		if !opts.DryRun {
			// Also after a failure: the binds whose file is gone should go.
			refreshAfterPack(ctx, rep.Actions, stderr, tell)
		}
		return 0
	})
	noteActiveTheme(rep.Actions, &rep.Notes, theme)
	return rep, err
}

// planPackRemoval gives the plan to show and, for RemoveOptions.Shown, the one
// the service made, which does not know the active theme.
func planPackRemoval(ctx context.Context, svc *deploy.Service, name string) (show, made deploy.RemoveReport, err error) {
	made, err = svc.RemovePack(ctx, deploy.RemoveOptions{Name: name, DryRun: true})
	show = made
	show.Notes = append([]string(nil), made.Notes...)
	noteActiveTheme(show.Actions, &show.Notes, activeThemeID())
	return show, made, err
}
