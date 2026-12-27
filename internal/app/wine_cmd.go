package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/wine"
)

const wineUsage = `Usage: kaiki wine [--json] status
       kaiki wine [--json] setup [--dry-run]
       kaiki wine [--json] driver [--dry-run] <wayland|x11>
       kaiki wine [--json] reset [--dry-run]

Windows programs through Wine. setup prepares ~/.wine, so that an .exe opens with
a double click; a ~/.wine that was there before is left as it is. driver chooses
how windows reach the screen: try x11 when a program misbehaves. reset moves the
~/.wine that setup made aside and deletes nothing.

Wine is not a sandbox: a Windows program can read and change your files.`

// wineTimeout bounds a change: setup takes some 20 seconds, and a hung Wine
// program must not hang the installer.
const wineTimeout = 5 * time.Minute

func buildWineService() *wine.Service {
	home, _ := os.UserHomeDir()
	return wine.New(wine.Deps{
		Prefix:   filepath.Join(home, ".wine"),
		DataDir:  "/usr/share/wine",
		NTSync:   "/dev/ntsync",
		Runner:   execRunner{},
		LookPath: exec.LookPath,
		Now:      time.Now,
	})
}

func runWine(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, wineUsage)
		return 0
	}
	svc := buildWineService()
	switch args[0] {
	case "status":
		if !requireNoArgs(args[1:], wineUsage, stderr) {
			return 2
		}
		st := svc.Status()
		return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatWineStatus(w, st) })
	case "setup", "driver", "reset":
		return runWineChange(ctx, svc, args[0], args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki wine: unknown subcommand %q\n%s\n", args[0], wineUsage)
		return 2
	}
}

func runWineChange(ctx context.Context, svc *wine.Service, action string, args []string, asJSON bool, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "print the plan and change nothing")
	if fs.Parse(args) != nil {
		return 2
	}
	want := 0
	if action == "driver" {
		want = 1
	}
	if fs.NArg() != want {
		_, _ = fmt.Fprintln(stderr, wineUsage)
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, wineTimeout)
	defer cancel()
	var rep wine.Report
	var err error
	switch action {
	case "setup":
		rep, err = svc.Setup(ctx, *dryRun)
		if err == nil && !*dryRun {
			rep.Notes = append(rep.Notes, wineDPINote(ctx, svc)...)
		}
	case "driver":
		rep, err = svc.SetDriver(ctx, fs.Arg(0), *dryRun)
	case "reset":
		rep, err = svc.Reset(ctx, *dryRun)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki wine %s: %v\n", action, err)
		return 1
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatWineReport(w, rep) })
}

func wineDPIText(st wine.Status) string {
	text := "96 (Wine's default)"
	if st.DPI > 0 {
		text = strconv.Itoa(st.DPI)
	}
	if st.DPIPending {
		text += ", matched to your monitor at the next login"
	}
	return text
}

// wineDPINote matches the DPI right away when setup runs in a session. Without
// one kaikid does it at the next login, so a failure is not worth a word.
func wineDPINote(ctx context.Context, svc *wine.Service) []string {
	hypr, _, _ := connectHyprFromEnv()
	if hypr == nil {
		return nil
	}
	if changed, err := matchWineDPI(ctx, svc, hypr); err != nil || !changed {
		return nil
	}
	return []string{fmt.Sprintf("DPI %d, to match your monitor", svc.Status().DPI)}
}

func formatWineReport(w io.Writer, rep wine.Report) {
	if rep.DryRun && len(rep.Steps) > 0 {
		_, _ = fmt.Fprintln(w, "Plan, nothing is changed:")
	}
	for _, s := range rep.Steps {
		mark := " "
		if s.Done {
			mark = "✓"
		}
		_, _ = fmt.Fprintf(w, "  %s %s\n", mark, s.Summary)
		if rep.DryRun && len(s.Command) > 0 {
			_, _ = fmt.Fprintf(w, "      %s\n", strings.Join(s.Command, " "))
		}
	}
	for _, n := range rep.Notes {
		_, _ = fmt.Fprintln(w, "  note: "+n)
	}
}

func formatWineStatus(w io.Writer, st wine.Status) {
	installed := "installed"
	if !st.Installed {
		installed = "missing " + strings.Join(st.Missing, ", ")
	}
	state := map[string]string{
		wine.StateNone:    "none yet; create it with: kaiki wine setup",
		wine.StateForeign: "yours, KaikiDE leaves it alone",
		wine.StatePending: "not finished; run again: kaiki wine setup",
		wine.StateReady:   "ready",
	}[st.State]
	_, _ = fmt.Fprintf(w, "Wine:    %s\nPrefix:  %s (%s)\n", installed, st.Prefix, state)
	if st.State == wine.StateReady || st.State == wine.StateForeign {
		driver := st.Driver
		if driver == "" {
			driver = "Wine's default (x11 first)"
		}
		_, _ = fmt.Fprintf(w, "Driver:  %s\n", driver)
		_, _ = fmt.Fprintf(w, "DPI:     %s\n", wineDPIText(st))
	}
	ntsync := "off (Wine works without it)"
	if st.NTSync {
		ntsync = "on"
	}
	_, _ = fmt.Fprintf(w, "NTSync:  %s\n", ntsync)
}
