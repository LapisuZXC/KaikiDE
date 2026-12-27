package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/lang"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

const langUsage = "Usage: kaiki lang [--json] [list | current | set [--dry-run] <id> | next [--dry-run] | prev [--dry-run] | order [--dry-run] [<id>... | reset]]"

// langArgs is a parsed `kaiki lang` call.
type langArgs struct {
	asJSON bool
	cmd    string
	id     string
	dryRun bool
	order  []string
}

func runLang(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && isHelpArgs(args) {
		_, _ = fmt.Fprintln(stdout, langUsage)
		_, _ = fmt.Fprintln(stdout, "\nLists and switches input languages: Hyprland's xkb layouts, plus the input")
		_, _ = fmt.Fprintln(stdout, "methods of fcitx5's current group when fcitx5 runs. Ids come from 'kaiki lang'.")
		_, _ = fmt.Fprintln(stdout, "'order' sets the order of the list, which the key, the bar and the menu share.")
		return 0
	}
	a, ok := parseLangArgs(args)
	if !ok {
		_, _ = fmt.Fprintln(stderr, langUsage)
		return 2
	}
	svc, closeSvc := buildLangService()
	defer closeSvc()
	var err error
	if strings.HasPrefix(a.cmd, "order") {
		err = execLangOrder(ctx, svc, a, stdout, stderr)
	} else {
		if _, broken := loadLangOrder(); broken != nil {
			_, _ = fmt.Fprintf(stderr, "kaiki lang: %v\n", broken)
		}
		err = execLang(ctx, svc, a, stdout)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki lang: %v\n", err)
		return 1
	}
	return 0
}

func parseLangArgs(args []string) (langArgs, bool) {
	var a langArgs
	a.asJSON, args = peelJSONFlag(args)
	a.cmd = "list"
	if len(args) > 0 {
		a.cmd, args = args[0], args[1:]
	}
	if len(args) > 0 && args[0] == "--dry-run" {
		a.dryRun, args = true, args[1:]
	}
	switch a.cmd {
	case "list", "current":
		return a, len(args) == 0 && !a.dryRun
	case "next", "prev":
		return a, len(args) == 0
	case "order":
		return parseLangOrder(a, args)
	case "set":
		a.id = strings.Join(args, " ")
		return a, len(args) == 1 && strings.TrimSpace(a.id) != ""
	default:
		return a, false
	}
}

func parseLangOrder(a langArgs, args []string) (langArgs, bool) {
	if len(args) == 1 && args[0] == "reset" {
		a.cmd = "order-reset"
		return a, true
	}
	a.order = args
	return a, len(args) > 0 || !a.dryRun
}

func execLang(ctx context.Context, svc *lang.Service, a langArgs, stdout io.Writer) error {
	if a.dryRun {
		return planLang(ctx, svc, a, stdout)
	}
	var st lang.State
	var err error
	switch a.cmd {
	case "set":
		st, err = svc.Set(ctx, a.id)
	case "next", "prev":
		st, err = svc.Step(ctx, langDelta(a.cmd))
	default:
		st, err = svc.State(ctx)
	}
	if err != nil {
		return err
	}
	if a.cmd == "list" {
		return printLangList(stdout, st, a.asJSON)
	}
	return printLangCurrent(stdout, st, a.asJSON)
}

func planLang(ctx context.Context, svc *lang.Service, a langArgs, stdout io.Writer) error {
	var p lang.Plan
	var err error
	if a.cmd == "set" {
		p, err = svc.Plan(ctx, a.id)
	} else {
		p, err = svc.PlanStep(ctx, langDelta(a.cmd))
	}
	if err != nil {
		return err
	}
	if a.asJSON {
		return writeJSONLine(stdout, p)
	}
	_, err = fmt.Fprintln(stdout, describeLangPlan(p))
	return err
}

func langDelta(cmd string) int {
	if cmd == "prev" {
		return -1
	}
	return 1
}

func describeLangPlan(p lang.Plan) string {
	var steps []string
	if p.InputMethod != "" {
		steps = append(steps, "fcitx5 input method "+p.InputMethod)
	}
	if p.Layout >= 0 {
		steps = append(steps, fmt.Sprintf("xkb layout %d", p.Layout))
	}
	if len(steps) == 0 {
		return "dry run: " + p.ID + " is already active"
	}
	return "dry run: " + p.ID + " would switch " + strings.Join(steps, ", then ")
}

func printLangList(w io.Writer, st lang.State, asJSON bool) error {
	if asJSON {
		return writeJSONLine(w, st)
	}
	for _, e := range st.Entries {
		mark := " "
		if e.Active {
			mark = "*"
		}
		if _, err := fmt.Fprintf(w, "%s %-3s %-28s %s\n", mark, e.Label, e.Name, e.ID); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "source: %s\n", st.Source)
	return err
}

func printLangCurrent(w io.Writer, st lang.State, asJSON bool) error {
	cur, _ := st.Current()
	if asJSON {
		return writeJSONLine(w, cur)
	}
	_, err := fmt.Fprintf(w, "%s %s\n", cur.Label, cur.Name)
	return err
}

// buildLangService connects to Hyprland and the session bus when they exist; the
// service falls back to whichever source answers.
func buildLangService() (*lang.Service, func()) {
	hypr, _, _ := connectHyprFromEnv()
	bus, err := dbus.ConnectSession()
	if err != nil {
		bus = nil
	}
	return newLangService(hypr, bus), func() { _ = bus.Close() }
}

func newLangService(hypr *hypripc.Client, bus *dbus.Client) *lang.Service {
	deps := lang.Deps{LayoutNames: readLayoutNames(), Order: langOrder}
	// Typed nil pointers would make non-nil interfaces, so only set real clients.
	if hypr != nil {
		deps.XKB = hypr
	}
	if bus != nil {
		deps.IM = bus
	}
	return lang.NewService(deps)
}

func readLayoutNames() map[string]string {
	f, err := os.Open(lang.DefaultLayoutList)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	return lang.ParseLayoutNames(f)
}
