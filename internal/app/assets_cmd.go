package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/assets"
)

func kaikiDataDir() string {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" {
		return filepath.Join(xdg, "kaiki")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "kaiki")
}

func buildAssetsService() *assets.Service {
	dataDir := kaikiDataDir()
	fallbackDir := ""
	if dataDir != "" {
		fallbackDir = filepath.Join(dataDir, "fallback")
	}
	return assets.New(assets.Deps{
		DataDir:             dataDir,
		SystemWallpapersDir: "/usr/share/kaiki/wallpapers",
		FallbackDir:         fallbackDir,
	})
}

func runAssets(_ context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printAssetsUsage(stdout)
		return 0
	}
	svc := buildAssetsService()
	return dispatchAssets(svc, args[0], args[1:], asJSON, stdout, stderr)
}

func dispatchAssets(svc *assets.Service, sub string, args []string, asJSON bool, stdout, stderr io.Writer) int {
	switch sub {
	case "list":
		return runAssetsList(svc, args, asJSON, stdout, stderr)
	case "import":
		return runAssetsImport(svc, args, asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki assets: unknown subcommand %q\n", sub)
		printAssetsUsage(stderr)
		return 2
	}
}

func runAssetsList(svc *assets.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki assets [--json] list <theme-id>")
		return 2
	}
	items, err := svc.ListWallpapers(args[0])
	if err != nil {
		return assetsError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, items, func(w io.Writer) { formatWallpaperList(w, items) })
}

func runAssetsImport(svc *assets.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("assets import", flag.ContinueOnError)
	fs.SetOutput(stderr)
	minW := fs.Int("min-width", 1920, "minimum width in pixels")
	minH := fs.Int("min-height", 1080, "minimum height in pixels")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 2 || *minW <= 0 || *minH <= 0 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki assets [--json] import [--min-width=1920] [--min-height=1080] <theme-id> <file-path>")
		return 2
	}
	entry, err := svc.ImportWallpaper(fs.Arg(0), fs.Arg(1), assets.ImportOptions{MinWidth: *minW, MinHeight: *minH})
	if err != nil {
		return assetsError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, entry, func(w io.Writer) { formatImportedWallpaper(w, entry) })
}

func assetsError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki assets: %v\n", err)
	if errors.Is(err, assets.ErrInvalidArgument) {
		return 2
	}
	return 1
}
