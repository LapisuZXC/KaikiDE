package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/layout"
)

func kaikiDirs() layout.Dirs {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return layout.Resolve(os.Getenv, home)
}

// kaikiConfigRoot is $XDG_CONFIG_HOME: domain modules join "kaiki" themselves
// because they also write other apps' configs under it.
func kaikiConfigRoot() string { return kaikiDirs().ConfigRoot }

func kaikiStateDir() string { return kaikiDirs().State }

func kaikiDataDir() string { return kaikiDirs().Data }

func kaikiCacheDir() string {
	if dir := kaikiDirs().Cache; dir != "" {
		return dir
	}
	return filepath.Join(os.TempDir(), "kaiki-cache")
}

// migrateLayout copies files left by 0.1 into the XDG layout before any
// command reads them. A dry run must write nothing, so it skips the copy and
// reads the new paths as they are.
func migrateLayout(args []string, stderr io.Writer) {
	if slices.Contains(args, "--dry-run") {
		return
	}
	rep := layout.Migrate(kaikiDirs())
	for _, c := range rep.Copied {
		_, _ = fmt.Fprintf(stderr, "kaiki: copied %s to %s (the old file is kept)\n", c.From, c.To)
	}
	for _, w := range rep.Warnings {
		_, _ = fmt.Fprintf(stderr, "kaiki: layout migration: %s\n", w)
	}
}
