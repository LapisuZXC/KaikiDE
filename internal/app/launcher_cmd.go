package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/launcher"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

var errNoShell = errors.New("the shell is not running (kaiki-shell.service)")

// newLauncherService reads the applications of this session; hypr may be nil.
func newLauncherService(hypr *hypripc.Client) *launcher.Service {
	deps := launcher.Deps{
		DataDirs:   applicationDataDirs(os.Getenv),
		ConfigFile: filepath.Join(kaikiDirs().Config, launcher.FileName),
		Locale:     messageLocale(os.Getenv),
		Desktops:   strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":"),
		LookPath:   exec.LookPath,
	}
	if hypr != nil {
		deps.Hypr = hypr
	}
	return launcher.New(deps)
}

// applicationDataDirs are the directories applications/ is looked for in, the
// user's own first (XDG Base Directory Specification).
func applicationDataDirs(getenv func(string) string) []string {
	home := getenv("XDG_DATA_HOME")
	if home == "" {
		home = filepath.Join(getenv("HOME"), ".local", "share")
	}
	system := getenv("XDG_DATA_DIRS")
	if system == "" {
		system = "/usr/local/share:/usr/share"
	}
	dirs := []string{home}
	for _, d := range filepath.SplitList(system) {
		if filepath.IsAbs(d) {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

func messageLocale(getenv func(string) string) string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(name); v != "" {
			return v
		}
	}
	return ""
}

func printLauncherUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage: kaiki launcher [--json] list

Lists the applications of the eye launcher in their order, by id. Those ids go
into ~/.config/kaiki/launcher.json: first, hidden and marks.
`+"`kaiki ui launcher` opens a launcher, `kaiki desktop set --launcher=rofi|eyes` picks it.\n")
}

func runLauncher(_ context.Context, args []string, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		printLauncherUsage(stdout)
		return 0
	}
	fs := flag.NewFlagSet("launcher", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 || fs.Arg(0) != "list" {
		printLauncherUsage(stderr)
		return 2
	}
	list, err := newLauncherService(nil).List()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki launcher: %v\n", err)
		return 1
	}
	if list.Problem != "" {
		_, _ = fmt.Fprintf(stderr, "Not in effect: %s\n", list.Problem)
	}
	if *asJSON {
		if err := writeJSONLine(stdout, list); err != nil {
			_, _ = fmt.Fprintf(stderr, "kaiki launcher: %v\n", err)
			return 1
		}
		return 0
	}
	for _, a := range list.Apps {
		_, _ = fmt.Fprintf(stdout, "%-44s %s\n", a.ID, a.Name)
	}
	return 0
}

// runUILauncher opens the launcher the user chose. rofi stands in for the
// eyes when nobody can draw them: a desktop must have a launcher.
func runUILauncher(ctx context.Context, mode string, stderr io.Writer) int {
	if mode == "pretty" || (mode == "auto" && buildDesktopService().Status().Values.Launcher == desktop.LauncherEyes) {
		err := callEyeLauncher(ctx)
		if err == nil {
			return 0
		}
		_, _ = fmt.Fprintf(stderr, "kaiki ui launcher: %v\n", err)
		if mode == "pretty" {
			return 1
		}
	}
	return toggleRofi(ctx, stderr)
}

// callEyeLauncher goes through kaikid only, unlike the calls of the panels:
// a shell that has lost kaikid would open with no application to start.
func callEyeLauncher(ctx context.Context) error {
	var res shellCallResult
	reached, err := tryDaemonCall(ctx, protocol.MethodShellCall, shellCallParams{Target: "launcher", Function: "toggle"}, &res)
	switch {
	case !reached:
		return errNoKaikid
	case err != nil:
		return err
	case !res.Delivered:
		return errNoShell
	}
	return nil
}

// toggleRofi closes an open rofi, or opens it with the applications.
func toggleRofi(ctx context.Context, stderr io.Writer) int {
	if exec.CommandContext(ctx, "pkill", "-x", "rofi").Run() == nil {
		return 0
	}
	// No pipe for its output: an application it starts would inherit that, and
	// this command would then wait for the application to end.
	if err := exec.CommandContext(ctx, "rofi", "-show", "drun").Run(); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki ui launcher: rofi: %v\n", err)
		return 1
	}
	return 0
}

type launcherLaunchParams struct {
	ID string `json:"id"`
}

func (d *daemonRuntime) registerLauncherHandlers() {
	d.handle(protocol.MethodLauncherList, func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
		list, err := d.launcherSvc.List()
		if err != nil {
			return nil, mapLauncherError(err)
		}
		return list, nil
	})
	d.handle(protocol.MethodLauncherLaunch, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p launcherLaunchParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		if err := d.launcherSvc.Launch(ctx, p.ID); err != nil {
			return nil, mapLauncherError(err)
		}
		return notifyAck(), nil
	})
	d.handle(protocol.MethodLauncherWindow, func(ctx context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p appsWindowParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		w, err := d.launcherSvc.Window(ctx, p.Address)
		if err != nil {
			return nil, mapLauncherError(err)
		}
		return w, nil
	})
}

func mapLauncherError(err error) *protocol.RPCError {
	switch {
	case errors.Is(err, launcher.ErrNoHyprland):
		return errNoHyprland()
	case errors.Is(err, launcher.ErrNoApp), errors.Is(err, launcher.ErrNoWindow):
		return &protocol.RPCError{Code: protocol.CodeNotFound, Message: err.Error()}
	}
	return mapDomainRPCError(err)
}
