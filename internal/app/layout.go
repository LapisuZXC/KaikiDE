package app

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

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

// migrateLayout moves files left by 0.1 into the XDG layout before any
// command reads them. A dry run must write nothing, so it skips the move and
// reads the new paths as they are.
func migrateLayout(args []string, stderr io.Writer) {
	if slices.ContainsFunc(args, isDryRunFlag) {
		return
	}
	rep := layout.Migrate(kaikiDirs())
	for _, c := range rep.Copied {
		_, _ = fmt.Fprintf(stderr, "kaiki: copied %s to %s\n", c.From, c.To)
	}
	for _, path := range rep.Removed {
		_, _ = fmt.Fprintf(stderr, "kaiki: removed %s, left from KaikiDE 0.1\n", path)
	}
	for _, w := range rep.Warnings {
		_, _ = fmt.Fprintf(stderr, "kaiki: layout migration: %s\n", w)
	}
}

// isDryRunFlag accepts every spelling Go's flag package parses as a true
// --dry-run: one or two dashes, bare or with a boolean value.
func isDryRunFlag(arg string) bool {
	name, value, hasValue := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
	if name != "dry-run" || !strings.HasPrefix(arg, "-") {
		return false
	}
	if !hasValue {
		return true
	}
	on, err := strconv.ParseBool(value)
	return err != nil || on // an unparsable value fails the command anyway; stay safe
}
