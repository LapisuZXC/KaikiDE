package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/login"
)

const loginUsage = `Usage: kaiki login [--json] enable [--dry-run] [--yes]
       kaiki login [--json] disable [--dry-run] [--yes]
       kaiki login [--json] status

A graphical login screen (SDDM) in the look of the active theme, instead of the
text login on TTY1. enable and disable print every command that needs sudo and
ask before running it; the change takes effect at the next boot. The bootloader
is not touched, and a password is always required.`

func buildLoginService() *login.Service {
	return login.New(login.Deps{
		ConfigDir: kaikiConfigRoot(),
		UID:       os.Getuid(),
		Runner:    execRunner{},
		LookPath:  exec.LookPath,
	})
}

func runLogin(ctx context.Context, args []string, in Input, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, loginUsage)
		return 0
	}
	svc := buildLoginService()
	switch args[0] {
	case "status":
		if !requireNoArgs(args[1:], loginUsage, stderr) {
			return 2
		}
		st := svc.Status()
		return writeOutput(stdout, stderr, asJSON, st, func(w io.Writer) { formatLoginStatus(w, st) })
	case "enable":
		return runLoginChange(ctx, args, svc.Enable, in, asJSON, stdout, stderr)
	case "disable":
		return runLoginChange(ctx, args, svc.Disable, in, asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki login: unknown subcommand %q\n%s\n", args[0], loginUsage)
		return 2
	}
}

type loginChange func(ctx context.Context, dryRun bool) (login.Report, error)

type loginFlags struct{ dryRun, yes bool }

func parseLoginFlags(action string, args []string, in Input, stderr io.Writer) (loginFlags, bool) {
	var f loginFlags
	fs := flag.NewFlagSet(action, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&f.dryRun, "dry-run", false, "print the plan and change nothing")
	fs.BoolVar(&f.yes, "yes", false, "run the plan without asking (sudo may still ask for your password)")
	if fs.Parse(args) != nil || !requireNoArgs(fs.Args(), loginUsage, stderr) {
		return f, false
	}
	if !f.dryRun && !f.yes && !in.Terminal {
		_, _ = fmt.Fprintf(stderr, "kaiki login %s: not running in a terminal; pass --yes to go ahead (or --dry-run to preview)\n", action)
		return f, false
	}
	return f, true
}

func runLoginChange(ctx context.Context, args []string, change loginChange, in Input, asJSON bool, stdout, stderr io.Writer) int {
	action := args[0]
	flags, ok := parseLoginFlags(action, args[1:], in, stderr)
	if !ok {
		return 2
	}
	plan, err := change(ctx, true)
	if err != nil {
		return loginError(stderr, action, err)
	}
	if action == "enable" {
		plan.Notes = append(plan.Notes, oldAutostartNote()...)
	}
	if flags.dryRun || len(plan.Steps) == 0 {
		return writeOutput(stdout, stderr, asJSON, plan, func(w io.Writer) { formatLoginReport(w, plan) })
	}
	if !flags.yes {
		formatLoginReport(stderr, plan)
		if !in.confirm(stderr, "Run these commands? [y/N] ") {
			_, _ = fmt.Fprintf(stderr, "kaiki login %s: nothing changed\n", action)
			return 1
		}
	}
	rep, err := change(ctx, false)
	rep.Notes = plan.Notes
	if err != nil {
		formatLoginReport(stderr, rep)
		return loginError(stderr, action, err)
	}
	if action == "enable" {
		rep.Notes = append(rep.Notes, applyLoginTheme(ctx)...)
	}
	return writeOutput(stdout, stderr, asJSON, rep, func(w io.Writer) { formatLoginReport(w, rep) })
}

// applyLoginTheme only notes a failure: the greeter has a look of its own to fall back to.
func applyLoginTheme(ctx context.Context) []string {
	if err := buildThemeService().ApplyLogin(ctx); err != nil {
		return []string{"the login screen keeps its default look until the next theme switch: " + err.Error()}
	}
	return nil
}

// oldAutostartNote warns about a TTY1 autostart block from before the login
// screen existed: it also fires inside SDDM's session and ignores the choice made there.
func oldAutostartNote() []string {
	home, _ := os.UserHomeDir()
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(home, ".bash_profile")))
	if err != nil || !strings.Contains(string(raw), "# >>> kaiki uwsm >>>") || strings.Contains(string(raw), "XDG_SESSION_TYPE") {
		return nil
	}
	return []string{"~/.bash_profile has an older TTY1 autostart block; update it with: kaiki deploy apply --with-autostart"}
}

func loginError(stderr io.Writer, action string, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki login %s: %v\n", action, err)
	return 1
}

func formatLoginReport(w io.Writer, rep login.Report) {
	switch {
	case len(rep.Steps) == 0:
		_, _ = fmt.Fprintln(w, "The login screen is not set up; nothing to undo.")
	case rep.DryRun:
		_, _ = fmt.Fprintf(w, "Plan to %s the login screen:\n", rep.Action)
	default:
		_, _ = fmt.Fprintf(w, "Login screen, %s:\n", rep.Action)
	}
	for _, s := range rep.Steps {
		mark := " "
		if s.Done {
			mark = "✓"
		}
		_, _ = fmt.Fprintf(w, "  %s %s\n      %s\n", mark, s.Summary, strings.Join(s.Command, " "))
	}
	for _, n := range rep.Notes {
		_, _ = fmt.Fprintln(w, "  note: "+n)
	}
	if !rep.DryRun {
		formatLoginNext(w, rep)
	}
}

func formatLoginNext(w io.Writer, rep login.Report) {
	if len(rep.Steps) == 0 || !rep.Steps[len(rep.Steps)-1].Done {
		return
	}
	_, _ = fmt.Fprintln(w, "Takes effect at the next boot.")
	if rep.Action == "enable" {
		_, _ = fmt.Fprintln(w, "If the screen ever fails, log in on TTY3 (Ctrl+Alt+F3) and run: kaiki login disable")
	}
}

func formatLoginStatus(w io.Writer, st login.Status) {
	state := "off"
	if st.Enabled {
		state = "on, from the next boot"
	}
	dm, th := st.DisplayManager, st.Theme
	if dm == "" {
		dm = "none (text login)"
	}
	if th == "" {
		th = "none"
	}
	_, _ = fmt.Fprintf(w, "Login screen:    %s\nDisplay manager: %s\nSDDM theme:      %s\n", state, dm, th)
	if st.Enabled && st.DataDir == "" {
		_, _ = fmt.Fprintln(w, "  note: it does not follow your theme; run: kaiki login enable")
	}
	for _, n := range st.Notes {
		_, _ = fmt.Fprintln(w, "  note: "+n)
	}
}
