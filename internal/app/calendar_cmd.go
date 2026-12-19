package app

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func runCalendar(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	asJSON, args := peelJSONFlag(args)
	if isHelpArgs(args) {
		printCalendarUsage(stdout)
		return 0
	}
	svc := buildCalendarService(nil)
	switch args[0] {
	case "vaults":
		return runCalendarVaults(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "set-vault":
		return runCalendarSetVault(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "day":
		return runCalendarDay(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "month":
		return runCalendarMonth(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "add":
		return runCalendarAdd(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "toggle":
		return runCalendarToggle(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "delete":
		return runCalendarDelete(ctx, svc, args[1:], asJSON, stdout, stderr)
	case "open":
		return runCalendarOpen(ctx, svc, args[1:], asJSON, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki calendar: unknown subcommand %q\n", args[0])
		return 2
	}
}

func runCalendarVaults(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if !requireNoArgs(args, "Usage: kaiki calendar [--json] vaults", stderr) {
		return 2
	}
	var res calendarVaultsResult
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarVaults, nil, &res)
	if !used {
		res.Active, res.Vaults, err = svc.ActiveVault()
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatCalendarVaults(w, res) })
}

func runCalendarSetVault(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] set-vault <name>")
		return 2
	}
	var v calendar.Vault
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarSetVault, calendarSetVaultParams{Name: args[0]}, &v)
	if !used {
		v, err = svc.SetActiveVault(args[0])
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, v, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "active vault: %s (%s)\n", v.Name, v.Path)
	})
}

func runCalendarDay(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] day [YYYY-MM-DD]")
		return 2
	}
	day := time.Now().Format("2006-01-02")
	if len(args) == 1 {
		if strings.TrimSpace(args[0]) == "" {
			_, _ = fmt.Fprintln(stderr, "kaiki calendar day: date cannot be empty (want YYYY-MM-DD)")
			return 2
		}
		day = args[0]
	}
	var res calendarDayResult
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarDay, calendarDayParams{Day: day}, &res)
	if !used {
		var items []calendar.DayItem
		items, err = svc.LoadDayItems(day)
		res = calendarDayResult{Day: day, Items: items}
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatCalendarDay(w, res) })
}

func runCalendarMonth(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	if len(args) > 1 {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] month [YYYY-MM]")
		return 2
	}
	year, month, ok := parseMonthArg(args, stderr)
	if !ok {
		return 2
	}
	var res calendarMonthResult
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarMonth, calendarMonthParams{Year: year, Month: month}, &res)
	if !used {
		var markers map[int]calendar.DayMarker
		markers, err = svc.MonthMarkers(year, month)
		res = calendarMonthResult{Year: year, Month: month, Markers: markers}
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatCalendarMonth(w, res) })
}

func runCalendarAdd(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	p, ok := parseCalendarAddArgs(args, stderr)
	if !ok {
		return 2
	}
	var item calendar.DayItem
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarAdd, p, &item)
	if !used {
		item, err = svc.AddItem(p.Day, p.Title, p.Time)
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, item, func(w io.Writer) { formatDayItemLine(w, item) })
}

func runCalendarToggle(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	day, idx, ok := parseDayLineArgs(args, "Usage: kaiki calendar [--json] toggle <YYYY-MM-DD> <line-idx>", stderr)
	if !ok {
		return 2
	}
	var item calendar.DayItem
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarToggle, calendarLineParams{Day: day, LineIdx: &idx}, &item)
	if !used {
		item, err = svc.ToggleItem(day, idx)
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, item, func(w io.Writer) { formatDayItemLine(w, item) })
}

func runCalendarDelete(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	day, idx, ok := parseDayLineArgs(args, "Usage: kaiki calendar [--json] delete <YYYY-MM-DD> <line-idx>", stderr)
	if !ok {
		return 2
	}
	res := calendarDeleteResult{Deleted: true, Day: day, LineIdx: idx}
	used, err := tryDaemonCall(ctx, protocol.MethodCalendarDelete, calendarLineParams{Day: day, LineIdx: &idx}, &res)
	if !used {
		err = svc.DeleteItem(day, idx)
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "deleted %s line %d\n", day, idx)
	})
}

func parseMonthArg(args []string, stderr io.Writer) (int, int, bool) {
	if len(args) == 0 {
		now := time.Now()
		return now.Year(), int(now.Month()), true
	}
	if len(args[0]) != 7 {
		_, _ = fmt.Fprintf(stderr, "kaiki calendar month: invalid month %q (want YYYY-MM)\n", args[0])
		return 0, 0, false
	}
	t, err := time.Parse("2006-01", args[0])
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki calendar month: invalid month %q (want YYYY-MM)\n", args[0])
		return 0, 0, false
	}
	return t.Year(), int(t.Month()), true
}

func parseCalendarAddArgs(args []string, stderr io.Writer) (calendarAddParams, bool) {
	p := calendarAddParams{Day: time.Now().Format("2006-01-02")}
	var titleParts []string
	endOfFlags := false
	for _, arg := range args {
		if endOfFlags {
			titleParts = append(titleParts, arg)
			continue
		}
		switch {
		case arg == "--":
			endOfFlags = true
		case strings.HasPrefix(arg, "--day="):
			val := strings.TrimSpace(strings.TrimPrefix(arg, "--day="))
			if val == "" {
				_, _ = fmt.Fprintln(stderr, "kaiki calendar add: --day cannot be empty")
				return calendarAddParams{}, false
			}
			p.Day = val
		case strings.HasPrefix(arg, "--time="):
			p.Time = strings.TrimPrefix(arg, "--time=")
		case strings.HasPrefix(arg, "-"):
			_, _ = fmt.Fprintf(stderr, "kaiki calendar add: unknown flag %q\n", arg)
			return calendarAddParams{}, false
		default:
			titleParts = append(titleParts, arg)
		}
	}
	p.Title = strings.TrimSpace(strings.Join(titleParts, " "))
	if p.Title == "" {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] add [--day=YYYY-MM-DD] [--time=HH:MM[-HH:MM]] <title>")
		return calendarAddParams{}, false
	}
	return p, true
}

func parseDayLineArgs(args []string, usage string, stderr io.Writer) (string, int, bool) {
	if len(args) != 2 {
		_, _ = fmt.Fprintln(stderr, usage)
		return "", 0, false
	}
	idx, err := strconv.Atoi(args[1])
	if err != nil || idx < 0 {
		_, _ = fmt.Fprintf(stderr, "kaiki calendar: invalid line index %q\n", args[1])
		return "", 0, false
	}
	return args[0], idx, true
}

func formatCalendarVaults(w io.Writer, res calendarVaultsResult) {
	for _, v := range res.Vaults {
		mark := " "
		if v.Name == res.Active.Name {
			mark = "*"
		}
		_, _ = fmt.Fprintf(w, "%s %-18s %s (daily: %s)\n", mark, v.Name, v.Path, v.DailyFolder)
	}
}

func formatCalendarDay(w io.Writer, res calendarDayResult) {
	_, _ = fmt.Fprintf(w, "day %s (%d items)\n", res.Day, len(res.Items))
	for _, it := range res.Items {
		formatDayItemLine(w, it)
	}
}

func formatDayItemLine(w io.Writer, it calendar.DayItem) {
	box := "[ ]"
	if it.Done {
		box = "[x]"
	}
	if it.TimeStr != "" {
		_, _ = fmt.Fprintf(w, "%3d %s %s %s\n", it.LineIdx, box, it.TimeStr, it.Title)
		return
	}
	_, _ = fmt.Fprintf(w, "%3d %s %s\n", it.LineIdx, box, it.Title)
}

func formatCalendarMonth(w io.Writer, res calendarMonthResult) {
	_, _ = fmt.Fprintf(w, "month %04d-%02d (%d active days)\n", res.Year, res.Month, len(res.Markers))
	days := make([]int, 0, len(res.Markers))
	for d := range res.Markers {
		days = append(days, d)
	}
	slices.Sort(days)
	for _, d := range days {
		m := res.Markers[d]
		_, _ = fmt.Fprintf(w, "  %04d-%02d-%02d  events=%d tasks=%d pending=%d\n", res.Year, res.Month, d, m.Events, m.Tasks, m.Pending)
	}
}

type calendarOpenResult struct {
	Vault  string `json:"vault"`
	Day    string `json:"day"`
	Path   string `json:"path"`
	URI    string `json:"uri"`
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
	rel, err := filepath.Rel(filepath.Clean(v.Path), notePath)
	if err != nil {
		return calendarError(stderr, err)
	}
	uri := fmt.Sprintf("obsidian://open?vault=%s&file=%s",
		url.QueryEscape(v.Name),
		url.QueryEscape(strings.TrimSuffix(filepath.ToSlash(rel), ".md")),
	)
	if !dryRun {
		//nolint:gosec // G204: obsidian:// URI built from validated vault name and sanitized daily note path.
		if err := exec.CommandContext(ctx, "xdg-open", uri).Run(); err != nil {
			return calendarError(stderr, fmt.Errorf("xdg-open: %w", err))
		}
	}
	res := calendarOpenResult{Vault: v.Name, Day: day, Path: notePath, URI: uri, DryRun: dryRun}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) {
		_, _ = fmt.Fprintf(w, "%s\n", res.URI)
	})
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

func printCalendarUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki calendar [--json] <subcommand>")
	_, _ = fmt.Fprintln(w, "  vaults | set-vault <name>")
	_, _ = fmt.Fprintln(w, "  day [YYYY-MM-DD] | month [YYYY-MM]")
	_, _ = fmt.Fprintln(w, "  add [--day=YYYY-MM-DD] [--time=HH:MM[-HH:MM]] <title>")
	_, _ = fmt.Fprintln(w, "  toggle <YYYY-MM-DD> <line-idx> | delete <YYYY-MM-DD> <line-idx>")
	_, _ = fmt.Fprintln(w, "  open [--dry-run] [YYYY-MM-DD]")
}

func calendarError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki calendar: %v\n", err)
	return 1
}
