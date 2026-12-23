package app

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
)

// How `kaiki calendar open` shows a day ("opens" in its JSON output).
const (
	opensObsidian = "obsidian" // the note, in Obsidian
	opensFile     = "file"     // the note, in the default Markdown app
	opensPanel    = "panel"    // the calendar panel: there is no note yet
)

type calendarOpenResult struct {
	Vault  string `json:"vault"`
	Source string `json:"source"`
	Day    string `json:"day"`
	Path   string `json:"path"`
	URI    string `json:"uri,omitempty"`
	Opens  string `json:"opens"`
	DryRun bool   `json:"dry_run,omitempty"`
}

func runCalendarOpen(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	day, dryRun, ok := parseCalendarOpenArgs(args, stderr)
	if !ok {
		return 2
	}
	v, _, err := svc.ActiveVault()
	if err != nil {
		return calendarError(stderr, err)
	}
	notePath, err := calendar.DailyNotePath(v, day)
	if err != nil {
		return calendarError(stderr, err)
	}
	res := calendarOpenResult{Vault: v.Name, Source: v.Source, Day: day, Path: notePath, DryRun: dryRun}
	res.Opens, res.URI, err = calendarOpenTarget(v, notePath)
	if err != nil {
		return calendarError(stderr, err)
	}
	if !dryRun {
		if code := openCalendarDay(ctx, res, stdout, stderr); code != 0 {
			return code
		}
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatCalendarOpen(w, res) })
}

// calendarOpenTarget decides how a day is shown. Only an Obsidian vault has a
// handler for obsidian:// URIs; a Local note is a plain file. A Local day
// without a note has nothing to open, and creating an empty file here would be
// a write nobody asked for, so the panel opens instead.
func calendarOpenTarget(v calendar.Vault, notePath string) (opens, uri string, err error) {
	if v.Source != calendar.SourceObsidian {
		if _, statErr := os.Stat(notePath); statErr != nil {
			return opensPanel, "", nil
		}
		return opensFile, "", nil
	}
	rel, err := filepath.Rel(filepath.Clean(v.Path), notePath)
	if err != nil {
		return "", "", err
	}
	uri = fmt.Sprintf("obsidian://open?vault=%s&file=%s",
		url.QueryEscape(v.Name),
		url.QueryEscape(strings.TrimSuffix(filepath.ToSlash(rel), ".md")),
	)
	return opensObsidian, uri, nil
}

func openCalendarDay(ctx context.Context, res calendarOpenResult, stdout, stderr io.Writer) int {
	if res.Opens == opensPanel {
		// "open", not "toggle": a second right click must not close the panel.
		if callQuickshell(ctx, false, stderr, "kaiki", "open", "calendar") {
			return 0
		}
		return runUIFallbackTUI(ctx, "calendar", stdout, stderr)
	}
	target := res.Path
	if res.Opens == opensObsidian {
		target = res.URI
	}
	//nolint:gosec // G204: the target is a validated daily note path, or an obsidian:// URI built from it and the vault name.
	if err := exec.CommandContext(ctx, "xdg-open", target).Run(); err != nil {
		return calendarError(stderr, fmt.Errorf("xdg-open: %w", err))
	}
	return 0
}

func formatCalendarOpen(w io.Writer, res calendarOpenResult) {
	switch res.Opens {
	case opensObsidian:
		_, _ = fmt.Fprintf(w, "%s\n", res.URI)
	case opensPanel:
		_, _ = fmt.Fprintf(w, "%s\nno note for %s yet: opens the calendar panel\n", res.Path, res.Day)
	default:
		_, _ = fmt.Fprintf(w, "%s\n", res.Path)
	}
}

func parseCalendarOpenArgs(args []string, stderr io.Writer) (day string, dryRun, ok bool) {
	day = time.Now().Format("2006-01-02")
	var positional []string
	for _, a := range args {
		if a == "--dry-run" {
			dryRun = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] open [--dry-run] [YYYY-MM-DD]")
			return "", false, false
		}
		positional = append(positional, a)
	}
	if len(positional) > 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] open [--dry-run] [YYYY-MM-DD]")
		return "", false, false
	}
	if len(positional) == 1 {
		day = strings.TrimSpace(positional[0])
	}
	return day, dryRun, true
}
