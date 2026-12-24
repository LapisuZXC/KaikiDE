package app

import (
	"context"
	"fmt"
	"io"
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
	run, ok := calendarSubcommands()[args[0]]
	if !ok {
		_, _ = fmt.Fprintf(stderr, "kaiki calendar: unknown subcommand %q\n", args[0])
		return 2
	}
	return run(ctx, svc, args[1:], asJSON, stdout, stderr)
}

type calendarSubcommand func(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int

func calendarSubcommands() map[string]calendarSubcommand {
	return map[string]calendarSubcommand{
		"vaults":    runCalendarVaults,
		"set-vault": runCalendarSetVault,
		"settings":  runCalendarSettings,
		"day":       runCalendarDay,
		"month":     runCalendarMonth,
		"add":       runCalendarAdd,
		"toggle":    runCalendarToggle,
		"delete":    runCalendarDelete,
		"open":      runCalendarOpen,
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
	dryRun, svc, args := peelCalendarDryRun(svc, args)
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" {
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] set-vault [--dry-run] <name>")
		return 2
	}
	var v calendar.Vault
	used, err := tryDaemonChange(ctx, dryRun, protocol.MethodCalendarSetVault, calendarSetVaultParams{Name: args[0]}, &v)
	if !used {
		v, err = svc.SetActiveVault(args[0])
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, v, func(w io.Writer) {
		if dryRun {
			_, _ = fmt.Fprint(w, "would make the ")
		}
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
		markers, err = svc.MonthMarkers(ctx, year, month)
		res = calendarMonthResult{Year: year, Month: month, Markers: markers}
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) { formatCalendarMonth(w, res) })
}

func runCalendarAdd(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	dryRun, svc, args := peelCalendarDryRun(svc, args)
	p, ok := parseCalendarAddArgs(args, stderr)
	if !ok {
		return 2
	}
	var item calendar.DayItem
	used, err := tryDaemonChange(ctx, dryRun, protocol.MethodCalendarAdd, p, &item)
	if !used {
		item, err = svc.AddItem(p.Day, p.Title, p.Time)
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, item, func(w io.Writer) { formatChangedItem(w, svc, p.Day, item, dryRun) })
}

func runCalendarToggle(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	dryRun, svc, args := peelCalendarDryRun(svc, args)
	p, ok := parseDayLineArgs(args, "Usage: kaiki calendar [--json] toggle [--dry-run] [--line=<text>] <YYYY-MM-DD> <line-idx>", stderr)
	if !ok {
		return 2
	}
	var item calendar.DayItem
	used, err := tryDaemonChange(ctx, dryRun, protocol.MethodCalendarToggle, p, &item)
	if !used {
		item, err = svc.ToggleItem(p.Day, *p.LineIdx, p.Line)
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, item, func(w io.Writer) { formatChangedItem(w, svc, p.Day, item, dryRun) })
}

func runCalendarDelete(ctx context.Context, svc *calendar.Service, args []string, asJSON bool, stdout, stderr io.Writer) int {
	dryRun, svc, args := peelCalendarDryRun(svc, args)
	p, ok := parseDayLineArgs(args, "Usage: kaiki calendar [--json] delete [--dry-run] [--line=<text>] <YYYY-MM-DD> <line-idx>", stderr)
	if !ok {
		return 2
	}
	res := calendarDeleteResult{Deleted: !dryRun, Day: p.Day, LineIdx: *p.LineIdx}
	used, err := tryDaemonChange(ctx, dryRun, protocol.MethodCalendarDelete, p, &res)
	if !used {
		err = svc.DeleteItem(p.Day, *p.LineIdx, p.Line)
	}
	if err != nil {
		return calendarError(stderr, err)
	}
	return writeOutput(stdout, stderr, asJSON, res, func(w io.Writer) {
		verb := "deleted"
		if dryRun {
			verb = "would delete"
		}
		_, _ = fmt.Fprintf(w, "%s %s line %d\n", verb, p.Day, *p.LineIdx)
	})
}

// peelCalendarDryRun takes --dry-run off the arguments and, with it, swaps svc
// for one that writes nothing.
func peelCalendarDryRun(svc *calendar.Service, args []string) (bool, *calendar.Service, []string) {
	dryRun, args := peelDryRun(args)
	if dryRun {
		deps := calendarDeps(nil)
		deps.DryRun = true
		svc = calendar.New(deps)
	}
	return dryRun, svc, args
}

func formatChangedItem(w io.Writer, svc *calendar.Service, day string, item calendar.DayItem, dryRun bool) {
	if dryRun {
		if v, _, err := svc.ActiveVault(); err == nil {
			if path, err := calendar.DailyNotePath(v, day); err == nil {
				_, _ = fmt.Fprintf(w, "would write to %s:\n", path)
			}
		}
	}
	formatDayItemLine(w, item)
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
		_, _ = fmt.Fprintln(stderr, "Usage: kaiki calendar [--json] add [--dry-run] [--day=YYYY-MM-DD] [--time=HH:MM[-HH:MM]] <title>")
		return calendarAddParams{}, false
	}
	return p, true
}

func parseDayLineArgs(args []string, usage string, stderr io.Writer) (calendarLineParams, bool) {
	var p calendarLineParams
	var positional []string
	for _, a := range args {
		line, isLine := strings.CutPrefix(a, "--line=")
		switch {
		// An empty text, say from an unset variable, must not switch the check off.
		case isLine && line == "":
			_, _ = fmt.Fprintln(stderr, "kaiki calendar: --line cannot be empty")
			return p, false
		case isLine:
			p.Line = line
		default:
			positional = append(positional, a)
		}
	}
	if len(positional) != 2 {
		_, _ = fmt.Fprintln(stderr, usage)
		return p, false
	}
	idx, err := strconv.Atoi(positional[1])
	if err != nil || idx < 0 {
		_, _ = fmt.Fprintf(stderr, "kaiki calendar: invalid line index %q\n", positional[1])
		return p, false
	}
	p.Day, p.LineIdx = positional[0], &idx
	return p, true
}

func formatCalendarVaults(w io.Writer, res calendarVaultsResult) {
	for _, v := range res.Vaults {
		mark := " "
		if v.Name == res.Active.Name && v.Source == res.Active.Source {
			mark = "*"
		}
		_, _ = fmt.Fprintf(w, "%s %-18s %-8s %s (daily: %s)\n", mark, v.Name, v.Source, v.Path, v.DailyFolder)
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

func printCalendarUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki calendar [--json] <subcommand>")
	_, _ = fmt.Fprintln(w, "  vaults | set-vault [--dry-run] <name>")
	_, _ = fmt.Fprintln(w, "  settings [--dry-run] [--reminder-lead=<0-120|default>]")
	_, _ = fmt.Fprintln(w, "  day [YYYY-MM-DD] | month [YYYY-MM]")
	_, _ = fmt.Fprintln(w, "  add [--dry-run] [--day=YYYY-MM-DD] [--time=HH:MM[-HH:MM]] <title>")
	_, _ = fmt.Fprintln(w, "  toggle | delete [--dry-run] [--line=<text>] <YYYY-MM-DD> <line-idx>")
	_, _ = fmt.Fprintln(w, "  open [--dry-run] [YYYY-MM-DD]")
}

func calendarError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki calendar: %v\n", err)
	return 1
}
