package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// errNoOpener means neither an editor in a terminal nor xdg-open can be started.
var errNoOpener = errors.New("nothing to open a file with: install neovim or set $EDITOR (kitty runs it), or install xdg-open")

type configOpenParams struct {
	// ID is a listed file's id. There is no path parameter: kaikid starts a
	// program on this request, so the list alone decides on what.
	ID string `json:"id"`
	// Line is where to put the cursor, in an editor known to take it.
	Line int `json:"line,omitempty"`
}

type configOpenResult struct {
	ID        string `json:"id"`
	Path      string `json:"path"`
	OpensWith string `json:"opens_with"`
}

// fallbackEditor is KaikiDE's editor (ADR-0011), used when the environment
// names none: kaikid may have started before environment.d said so.
const fallbackEditor = "nvim"

// editorFields is the editor and its arguments: $VISUAL, else $EDITOR, split
// into fields ("code --wait"), else Neovim. The value is never given to a
// shell, so quotes in it mean nothing. A value is skipped when its program
// starts with a dash (it is no program, and before kitty it would be read as
// kitty's own option) or is not installed (kitty would open a window that
// closes at once, and the hub would say the file was opened). nil means there
// is no editor at all.
func editorFields(getenv func(string) string) []string {
	for _, value := range []string{getenv("VISUAL"), getenv("EDITOR"), fallbackEditor} {
		fields := strings.Fields(value)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "-") {
			continue
		}
		if _, err := exec.LookPath(fields[0]); err == nil {
			return fields
		}
	}
	return nil
}

// openerArgv is the command that opens path from outside a terminal: the
// editor in kitty, the terminal KaikiDE ships, or else xdg-open, which picks
// by file type and so may pick no text editor at all. path is a
// listed file's absolute path and goes in as one argument.
func openerArgv(getenv func(string) string, path string, line int) ([]string, error) {
	if editor := editorFields(getenv); editor != nil {
		if _, err := exec.LookPath("kitty"); err == nil {
			argv := append([]string{"kitty", "--class", "kaiki-terminal"}, editor...)
			return append(append(argv, lineArg(editor[0], line)...), path), nil
		}
	}
	if _, err := exec.LookPath("xdg-open"); err == nil {
		return []string{"xdg-open", path}, nil
	}
	return nil, errNoOpener
}

// lineArg is the argument that puts the cursor on a line. Only editors that
// read `+12` that way get it: another would open a file of that name.
func lineArg(editor string, line int) []string {
	if line <= 0 {
		return nil
	}
	switch filepath.Base(editor) {
	case "nvim", "vim", "vi", "nano", "micro", "kak":
		return []string{"+" + strconv.Itoa(line)}
	default:
		return nil
	}
}

// openerName is the program the user will see: the editor, not the terminal
// around it.
func openerName(argv []string) string {
	if argv[0] == "kitty" && len(argv) > 3 {
		return filepath.Base(argv[3])
	}
	return argv[0]
}

// openConfigFile starts the opener for a listed file and returns at once. It opens
// at line, when it is not 0 and the editor can be told.
func openConfigFile(id string, line int, stderr io.Writer) (configOpenResult, error) {
	f, err := openableConfigFile(id)
	if err != nil {
		return configOpenResult{}, err
	}
	argv, err := openerArgv(os.Getenv, f.Path, line)
	if err != nil {
		return configOpenResult{}, err
	}
	if err := startDetached(stderr, argv); err != nil {
		return configOpenResult{}, err
	}
	return configOpenResult{ID: f.ID, Path: f.Path, OpensWith: openerName(argv)}, nil
}

// startDetached starts argv without a shell and without waiting for it, in a
// scope of its own when systemd-run is there: otherwise the window would
// live in kaikid's cgroup and close with every kaikid restart.
func startDetached(stderr io.Writer, argv []string) error {
	if _, err := exec.LookPath("systemd-run"); err == nil {
		argv = append([]string{"systemd-run", "--user", "--scope", "--quiet", "--collect"}, argv...)
	}
	cmd := exec.CommandContext(context.Background(), argv[0], argv[1:]...) //nolint:gosec // G204: fixed launchers; the caller validated the arguments
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			_, _ = fmt.Fprintf(stderr, "kaiki: %s: %v\n", filepath.Base(argv[0]), err)
		}
	}()
	return nil
}

func (d *daemonRuntime) registerConfigHandlers() {
	d.srv.Handle(protocol.MethodConfigFiles, func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
		return configFilesReply(), nil
	})
	d.srv.Handle(protocol.MethodConfigOpen, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var p configOpenParams
		if rpcErr := decodeRequiredParams(raw, &p); rpcErr != nil {
			return nil, rpcErr
		}
		res, err := openConfigFile(p.ID, p.Line, d.stderr)
		if err != nil {
			return nil, configOpenRPCError(err)
		}
		return res, nil
	})
}

func configOpenRPCError(err error) *protocol.RPCError {
	switch {
	case errorsIsAny(err, errNotListedFile, errNothingToOpen):
		return &protocol.RPCError{Code: protocol.CodeNotFound, Message: err.Error()}
	case errors.Is(err, errNoOpener):
		return &protocol.RPCError{Code: protocol.CodeUnavailable, Message: err.Error()}
	default:
		return &protocol.RPCError{Code: protocol.CodeInternalError, Message: err.Error()}
	}
}
