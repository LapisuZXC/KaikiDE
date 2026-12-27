package app

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const (
	movedThemesTries = 10
	movedThemesDelay = time.Second
)

// keepMovedThemes looks after a desktop whose theme left the core with an
// upgrade: the theme stays, something is on the wallpaper, and the user is told
// once where the rest is.
func (d *daemonRuntime) keepMovedThemes(ctx context.Context) {
	ids, err := d.themeSvc.AdoptMoved()
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: %v\n", err)
	}
	// At login the wallpaper daemon and the notification server start next to
	// kaikid and may need a moment.
	d.retryAtLogin(ctx, "wallpaper", func() error { return d.themeSvc.CoverMissingWallpaper(ctx) })
	if len(ids) > 0 {
		d.retryAtLogin(ctx, "notification", func() error { return announceMovedThemes(ctx, ids) })
	}
}

func (d *daemonRuntime) retryAtLogin(ctx context.Context, what string, try func() error) {
	var err error
	for range movedThemesTries {
		if err = try(); err == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(movedThemesDelay):
		}
	}
	_, _ = fmt.Fprintf(d.stderr, "kaikid: moved themes: %s: %v\n", what, err)
}

func announceMovedThemes(ctx context.Context, ids []string) error {
	path, err := exec.LookPath("notify-send")
	if errors.Is(err, exec.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	body := "Your theme stays as it is. For its wallpapers, run:\nkaiki theme import " + theme.BaseThemesRepo
	title := "No longer part of KaikiDE itself: " + strings.Join(ids, ", ")
	_, _, err = execRunner{}.Run(ctx, path, "-a", "kaiki", title, body)
	return err
}
