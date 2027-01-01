package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/anim"
	"github.com/LapisuZXC/KaikiDE/internal/launcher"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// launcherPatience is how long the eyes may take to answer before rofi opens.
const launcherPatience = 1500 * time.Millisecond

var errOldKaikid = errors.New("the running kaikid has only rofi; restart it: systemctl --user restart kaikid")

var errNoShell = errors.New("the shell is not running (kaiki-shell.service)")

// newLauncherService reads the applications of this session; hypr may be nil.
func newLauncherService(hypr *hypripc.Client) *launcher.Service {
	deps := launcher.Deps{
		DataDirs:   dataDirs(),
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

func messageLocale(getenv func(string) string) string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := getenv(name); v != "" {
			return v
		}
	}
	return ""
}

func printLauncherUsage(w io.Writer) {
	_, _ = fmt.Fprint(w, `Usage: kaiki launcher [--json] <list|marks>

list   the applications of the eye launcher in their order, by id. Those ids go
       into ~/.config/kaiki/launcher.json: first, hidden and marks
marks  the names of the drawings an application can have there

`+"`kaiki ui launcher` opens a launcher, `kaiki theme ui set --launcher=rofi|eyes` picks it for the theme.\n")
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
	if fs.NArg() != 1 {
		printLauncherUsage(stderr)
		return 2
	}
	var err error
	switch fs.Arg(0) {
	case "list":
		err = printLauncherList(stdout, stderr, *asJSON)
	case "marks":
		err = printLauncherMarks(stdout, *asJSON)
	default:
		printLauncherUsage(stderr)
		return 2
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki launcher: %v\n", err)
		return 1
	}
	return 0
}

func printLauncherList(stdout, stderr io.Writer, asJSON bool) error {
	list, err := newLauncherService(nil).List()
	if err != nil {
		return err
	}
	if list.Problem != "" {
		_, _ = fmt.Fprintf(stderr, "Not in effect: %s\n", list.Problem)
	}
	if asJSON {
		return writeJSONLine(stdout, list)
	}
	for _, a := range list.Apps {
		_, _ = fmt.Fprintf(stdout, "%-44s %s\n", a.ID, a.Name)
	}
	return nil
}

func printLauncherMarks(stdout io.Writer, asJSON bool) error {
	names, err := newLauncherService(nil).Marks()
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSONLine(stdout, names)
	}
	_, err = fmt.Fprintln(stdout, strings.Join(names, "\n"))
	return err
}

// chosenLauncher is the one of the theme in force. A theme that does not load
// must not take the launcher along.
func chosenLauncher() string {
	svc := buildThemeService()
	id, err := svc.CurrentID()
	if err != nil {
		return theme.LauncherRofi
	}
	t, err := svc.Load(id)
	if err != nil {
		return theme.LauncherRofi
	}
	return t.UI.Launcher
}

// runUILauncher opens the launcher of the theme, or the one the user chose for it. rofi stands in for the
// eyes when nobody can draw them: a desktop must have a launcher.
func runUILauncher(ctx context.Context, mode string, stderr io.Writer) int {
	if mode == "pretty" || (mode == "auto" && chosenLauncher() == theme.LauncherEyes) {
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
	// A kaikid that hangs must not cost the user every launcher.
	ctx, cancel := context.WithTimeout(ctx, launcherPatience)
	defer cancel()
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
	// Its exit code says only that nothing was chosen, or that it was closed.
	var left *exec.ExitError
	if err := exec.CommandContext(ctx, "rofi", "-show", "drun").Run(); err != nil && !errors.As(err, &left) {
		_, _ = fmt.Fprintf(stderr, "kaiki ui launcher: rofi: %v\n", err)
		return 1
	}
	return 0
}

// filesOpeningRofi lists the Hyprland and Waybar files with a command for rofi
// of their own. They are the user's since they were installed, so an upgrade
// leaves them, and the chosen launcher would never open from there.
func filesOpeningRofi() []string {
	var out []string
	root := kaikiConfigRoot()
	for _, rel := range []string{"hypr/hyprland.lua", "hypr/user.lua", "hypr/keybinds/apps.lua", "waybar/config.jsonc"} {
		file := filepath.Join(root, rel)
		raw, err := os.ReadFile(filepath.Clean(file))
		if err == nil && opensRofi(string(raw)) {
			out = append(out, file)
		}
	}
	return out
}

// opensRofi reports whether a line that is no comment opens rofi's applications.
func opensRofi(text string) bool {
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		comment := strings.HasPrefix(line, "--") || strings.HasPrefix(line, "//")
		if !comment && rofiCommand.MatchString(line) && !strings.Contains(line, "kaiki ui launcher") {
			return true
		}
	}
	return false
}

var rofiCommand = regexp.MustCompile(`\brofi\b.* -show drun`)

// blurLauncher renews an animations.lua from before the launcher: its rule to
// blur what is behind the eyes is there.
func (d *daemonRuntime) blurLauncher(ctx context.Context) {
	d.animMu.Lock()
	defer d.animMu.Unlock()
	cfg, err := d.animSvc.LoadConfig()
	if err != nil || !cfg.BlurEnabled {
		return
	}
	raw, err := os.ReadFile(d.animSvc.OutputLuaPath())
	if err != nil || bytes.Contains(raw, []byte(`"kaiki-launcher"`)) {
		return
	}
	if _, err := d.animSvc.Apply(ctx, anim.ApplyOptions{}); err != nil {
		slog.Warn("blur behind the launcher", "err", err)
	}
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
	case errorsIsAny(err, launcher.ErrNoApp, launcher.ErrNoProgram, launcher.ErrNoWindow):
		return &protocol.RPCError{Code: protocol.CodeNotFound, Message: err.Error()}
	}
	return mapDomainRPCError(err)
}
