package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

const packListUsage = "Usage: kaiki pack [--json] list <dir|archive.tar.gz|git-url>"

// runPackList shows what --pack can name, so nobody has to browse the shared
// repository to find out. It only reads: a git URL is cloned and deleted.
func runPackList(ctx context.Context, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, packListUsage)
		return 2
	}
	src := fs.Arg(0)
	opts, cleanup, err := resolvePackSource(ctx, src)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki pack: %v\n", err)
		return 1
	}
	defer cleanup()
	packs, err := deploy.ListPacks(opts.Path)
	if err != nil {
		return deployError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, packs, func(w io.Writer) { formatPackList(w, src, packs) })
}

func formatPackList(w io.Writer, src string, packs []deploy.PackInfo) {
	if len(packs) == 0 {
		_, _ = fmt.Fprintf(w, "No packs in %s: a shared repository keeps them as packs/<name>/pack.json\n", src)
		return
	}
	width := 0
	for _, p := range packs {
		width = max(width, len(p.Name))
	}
	_, _ = fmt.Fprintf(w, "Packs in %s:\n", src)
	for _, p := range packs {
		about := p.Description
		if p.PackVersion != "" {
			about += " (" + p.PackVersion + ")"
		}
		_, _ = fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("  %-*s  %s", width, p.Name, strings.TrimSpace(about)), " "))
	}
	_, _ = fmt.Fprintf(w, "Apply one with: kaiki pack apply --pack <name> %s\n", src)
}
