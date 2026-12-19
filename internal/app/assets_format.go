package app

import (
	"fmt"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/assets"
)

func printAssetsUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki assets [--json] <list|import> [args...]")
}

func formatWallpaperList(w io.Writer, items []assets.WallpaperEntry) {
	if len(items) == 0 {
		_, _ = fmt.Fprintln(w, "No wallpapers found.")
		return
	}
	for _, it := range items {
		_, _ = fmt.Fprintf(w, "[%s] %s (%dx%d %s) %s\n", it.Source, it.Name, it.Width, it.Height, it.Mode, it.Path)
	}
}

func formatImportedWallpaper(w io.Writer, entry assets.WallpaperEntry) {
	_, _ = fmt.Fprintf(w, "Imported %s (%dx%d %s) -> %s\n", entry.Name, entry.Width, entry.Height, entry.Mode, entry.Path)
}
