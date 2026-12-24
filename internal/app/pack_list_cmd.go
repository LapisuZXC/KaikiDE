package app

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

const packListUsage = "Usage: kaiki pack [--json] list [<dir|archive.tar.gz|git-url>]"

// runPackList shows the installed packs, or, given a source, what --pack can
// name, so nobody has to browse the shared repository to find out. It only
// reads: a git URL is cloned and deleted.
func runPackList(ctx context.Context, svc *deploy.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() == 0 {
		return runInstalledPacks(svc, asJSON, stdout, stderr)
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
	listing, err := deploy.ListPacks(opts.Path)
	if err != nil {
		return deployError(stderr, err)
	}
	for _, name := range listing.Skipped {
		_, _ = fmt.Fprintf(stderr, "kaiki pack list: %q is skipped: a pack folder is named with lowercase letters, digits and '-'\n", "packs/"+name)
	}
	return writeOutput(stdout, stderr, asJSON, listing.Packs, func(w io.Writer) { formatPackList(w, src, listing) })
}

func runInstalledPacks(svc *deploy.Service, asJSON bool, stdout, stderr io.Writer) int {
	packs, err := svc.InstalledPacks()
	if err != nil {
		return deployError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, packs, func(w io.Writer) { formatInstalledPacks(w, packs) })
}

func formatInstalledPacks(w io.Writer, packs []deploy.InstalledPack) {
	if len(packs) == 0 {
		_, _ = fmt.Fprintln(w, "No installed packs are recorded; one applied before kaiki kept records is recorded when you apply it again")
		return
	}
	_, _ = fmt.Fprintln(w, "Installed packs:")
	rows := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, p := range packs {
		if p.Error != "" {
			_, _ = fmt.Fprintf(rows, "  %s\t-\t%s\t%s\n", p.Name, p.Status, p.Error)
			continue
		}
		source := p.Source
		if p.Pack != "" {
			source = p.Pack + " from " + p.Source
		}
		_, _ = fmt.Fprintf(rows, "  %s\t%s\t%s\t%s\t%s\n", p.Name, cmp.Or(p.PackVersion, "-"), packState(p), fileCount(p.Files), source+lostFiles(p))
	}
	_ = rows.Flush()
	for _, p := range packs {
		switch p.Status {
		case "removing":
			_, _ = fmt.Fprintf(w, "The removal of %[1]s did not finish; finish it with: kaiki pack remove %[1]s\n", p.Name)
		case "enabling", "disabling":
			_, _ = fmt.Fprintf(w, "%s is only partly switched; finish it with: kaiki pack %s %s\n", p.Name, strings.TrimSuffix(p.Status, "ing")+"e", p.Name)
		}
		if len(p.Loaded) > 0 {
			_, _ = fmt.Fprintf(w, "%[1]s is disabled, but in use all the same: %[2]s. Switch it off with: kaiki pack disable %[1]s\n", p.Name, strings.Join(p.Loaded, ", "))
		}
		if len(p.SwitchedOff) > 0 {
			_, _ = fmt.Fprintf(w, "%[1]s is enabled, but switched off: %[2]s. Switch it on with: kaiki pack enable %[1]s\n", p.Name, strings.Join(p.SwitchedOff, ", "))
		}
	}
}

// packState names what matters most: a pack that is off is that before it is
// installed, but an unfinished run comes first.
func packState(p deploy.InstalledPack) string {
	if p.Status == "installed" && !p.Enabled {
		return "disabled"
	}
	return p.Status
}

// lostFiles explains a count lower than the pack brought.
func lostFiles(p deploy.InstalledPack) string {
	if len(p.LostTo) == 0 {
		return ""
	}
	return " (files taken over by " + strings.Join(p.LostTo, ", ") + ")"
}

func fileCount(n int) string {
	if n == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", n)
}

func formatPackList(w io.Writer, src string, listing deploy.PackListing) {
	switch {
	case listing.SinglePack:
		_, _ = fmt.Fprintf(w, "%s is a single pack; apply it without --pack\n", src)
		return
	case len(listing.Packs) == 0:
		_, _ = fmt.Fprintf(w, "No packs in %s: a shared repository keeps them as packs/<name>/pack.json\n", src)
		return
	}
	width := 0
	for _, p := range listing.Packs {
		width = max(width, len(p.Name))
	}
	_, _ = fmt.Fprintf(w, "Packs in %s:\n", src)
	for _, p := range listing.Packs {
		_, _ = fmt.Fprintln(w, strings.TrimRight(fmt.Sprintf("  %-*s  %s", width, p.Name, packListAbout(p)), " "))
	}
	_, _ = fmt.Fprintf(w, "Apply one with: kaiki pack apply --pack <name> %s\n", src)
}

func packListAbout(p deploy.PackInfo) string {
	if p.Error != "" {
		return "cannot be applied: " + p.Error
	}
	about := p.Description
	if p.PackVersion != "" {
		about = strings.TrimSpace(about + " (" + p.PackVersion + ")")
	}
	return strings.TrimSpace(about + " " + packListModules(p))
}

// packListModules shows what a pack would touch before anyone applies it:
// its modules, and for config the ~/.config directories by name.
func packListModules(p deploy.PackInfo) string {
	if len(p.Modules) == 0 {
		return ""
	}
	parts := make([]string, 0, len(p.Modules))
	for _, mod := range p.Modules {
		switch mod {
		case deploy.PackModuleConfig:
			mod += ": " + strings.Join(p.ConfigDirs, " ")
		case deploy.PackModulePlugins:
			mod += ": " + strings.Join(p.Plugins, " ")
		}
		parts = append(parts, mod)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}
