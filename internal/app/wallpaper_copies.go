package app

import (
	"context"
	"fmt"
	"runtime/debug"
	"time"
)

// wallpaperCopyDelay keeps the work, up to a second of one core per wallpaper,
// out of the login and of a switch that is still on the screen.
const wallpaperCopyDelay = 3 * time.Second

// wantWallpaperCopies asks for copies after the wallpapers or the theme changed.
func (d *daemonRuntime) wantWallpaperCopies() {
	select {
	case d.wallpaperCopyCh <- struct{}{}:
	default: // asked for already
	}
}

// runWallpaperCopies makes the screen-sized copies of large wallpapers at the
// start and whenever they are asked for.
func (d *daemonRuntime) runWallpaperCopies(ctx context.Context) {
	d.wantWallpaperCopies()
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.wallpaperCopyCh:
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wallpaperCopyDelay):
		}
		made, err := d.themeSvc.PrepareWallpapers(ctx)
		if err != nil && ctx.Err() == nil {
			_, _ = fmt.Fprintf(d.stderr, "kaikid: %v\n", err)
		}
		if made > 0 {
			// A decoded wallpaper is up to 130 MB, which Go would hold for minutes.
			debug.FreeOSMemory()
		}
	}
}
