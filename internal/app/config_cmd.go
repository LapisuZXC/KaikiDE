package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

const configUsage = `Usage: kaiki config explain [--json] [domain[.field]]
       kaiki config files [--json]
       kaiki config edit [--dry-run] <id>
       kaiki config edit [--dry-run] --override <template>`

func printConfigHelp(w io.Writer) {
	_, _ = fmt.Fprintln(w, configUsage)
	_, _ = fmt.Fprintln(w, "\n`explain` prints every effective setting with the layer that set it and the")
	_, _ = fmt.Fprintln(w, "file to edit: field, value, layer, file. The layers, lowest first: default")
	_, _ = fmt.Fprintln(w, "(built in), theme (the active theme's file), user (a global key in a")
	_, _ = fmt.Fprintln(w, "~/.config/kaiki file), user-theme (a themes.<id> entry there) and local")
	_, _ = fmt.Fprintln(w, "(~/.config/kaiki/local.json, this machine only).")
	_, _ = fmt.Fprintf(w, "\nDomains: %s. Name one, or one field of it (anim.speed), to narrow the\nlist. Every key is described in docs/config.md.\n", explainDomainNames())
	_, _ = fmt.Fprintln(w, "\n`files` lists the files you may edit, by group, each with its id and state:")
	_, _ = fmt.Fprintln(w, "missing (the defaults apply), yours, broken (with the parse error), generated")
	_, _ = fmt.Fprintln(w, "(KaikiDE rewrites it; the line below says what to change instead), and for")
	_, _ = fmt.Fprintln(w, "templates built-in or overridden.")
	_, _ = fmt.Fprintln(w, "\n`edit <id>` opens a listed file in $VISUAL, else $EDITOR, else Neovim: right")
	_, _ = fmt.Fprintln(w, "here when run in a terminal, otherwise in a kitty window. xdg-open is used only")
	_, _ = fmt.Fprintln(w, "when there is no editor or no kitty. It takes an id from `files`, never a path,")
	_, _ = fmt.Fprintln(w, "and does not create a file that is missing. `edit --override <template>` first")
	_, _ = fmt.Fprintln(w, "copies a built-in template to ~/.config/kaiki/templates/, unless your copy is")
	_, _ = fmt.Fprintln(w, "already there.")
}

func runConfig(ctx context.Context, args []string, in Input, stdout, stderr io.Writer) int {
	if isHelpArgs(args) {
		printConfigHelp(stdout)
		return 0
	}
	switch args[0] {
	case "explain":
		return runConfigExplain(ctx, args[1:], stdout, stderr)
	case "files":
		return runConfigFiles(args[1:], stdout, stderr)
	case "edit":
		return runConfigEdit(ctx, args[1:], in, stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "kaiki config: unknown subcommand %q\n%s\n", args[0], configUsage)
		return 2
	}
}

func runConfigFiles(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("files", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		_, _ = fmt.Fprintln(stderr, configUsage)
		return 2
	}
	// Always read here, not through kaikid: the answer is the files, and
	// $EDITOR is this terminal's.
	res := configFilesReply()
	return writeOutput(stdout, stderr, *asJSON, res, func(w io.Writer) { formatConfigFiles(w, res) })
}

func formatConfigFiles(w io.Writer, res configFilesResult) {
	home, _ := os.UserHomeDir()
	for i, g := range res.Groups {
		if i > 0 {
			_, _ = fmt.Fprintln(w)
		}
		_, _ = fmt.Fprintln(w, g.Title)
		var rows []configFile
		for _, f := range res.Files {
			if f.Group == g.ID {
				f.Path = shortenHome(f.Path, home)
				rows = append(rows, f)
			}
		}
		formatConfigFileRows(w, rows)
	}
}

func formatConfigFileRows(w io.Writer, rows []configFile) {
	if len(rows) == 0 {
		_, _ = fmt.Fprintln(w, "  (none)")
	}
	// The columns are padded by hand: a note line between two rows would
	// end a tabwriter's column block and the rows would not align.
	var idW, stateW, pathW int
	for _, f := range rows {
		idW, stateW, pathW = max(idW, len(f.ID)), max(stateW, len(f.State)), max(pathW, len(f.Path))
	}
	for _, f := range rows {
		_, _ = fmt.Fprintf(w, "  %-*s  %-*s  %-*s  %s\n", idW, f.ID, stateW, f.State, pathW, f.Path, f.Purpose)
		for _, note := range configFileNotes(f) {
			_, _ = fmt.Fprintf(w, "      %s\n", note)
		}
	}
}

// configFileNotes are the lines under a file that needs a word more.
func configFileNotes(f configFile) []string {
	var notes []string
	if f.Error != "" {
		notes = append(notes, "error: "+f.Error)
	}
	if f.ShadowsBuiltin {
		notes = append(notes, "replaces the built-in theme of the same id")
	}
	if f.Instead != "" {
		notes = append(notes, "instead: "+f.Instead)
	}
	return notes
}

func runConfigEdit(ctx context.Context, args []string, in Input, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("edit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dryRun := fs.Bool("dry-run", false, "print what would be copied and run")
	override := fs.Bool("override", false, "copy a built-in template to ~/.config/kaiki/templates/ first")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		_, _ = fmt.Fprintln(stderr, configUsage)
		return 2
	}
	id := fs.Arg(0)
	if *override {
		var err error
		if id, err = overrideTemplate(id, *dryRun, stdout); err != nil {
			return configEditError(stderr, err)
		}
	}
	if err := editConfigFile(ctx, id, in, *dryRun, stdout, stderr); err != nil {
		return configEditError(stderr, err)
	}
	return 0
}

func configEditError(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintf(stderr, "kaiki config edit: %v\n", err)
	var rpcErr *protocol.RPCError
	if errorsIsAny(err, errNotListedFile, theme.ErrNotFound) || (errors.As(err, &rpcErr) && rpcErr.Code == protocol.CodeInvalidParams) {
		return 2
	}
	return 1
}

// overrideTemplate makes the user's own copy of a built-in template, unless
// one is there already, and returns its id. Only a built-in template's name
// is accepted, so the copy can land nowhere but in templates/.
func overrideTemplate(name string, dryRun bool, stdout io.Writer) (string, error) {
	name = strings.TrimPrefix(name, "templates/")
	src, err := theme.BuiltinTemplate(name)
	if err != nil {
		return "", fmt.Errorf("%w; the names are: %s", err, strings.Join(theme.TemplateNames(), ", "))
	}
	id := "templates/" + name
	dst := filepath.Join(kaikiDirs().Config, "templates", name)
	if _, err := os.Lstat(dst); err == nil {
		return id, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if dryRun {
		_, _ = fmt.Fprintf(stdout, "would copy the built-in %s to %s\n", name, dst)
		return id, nil
	}
	if err := writeConfigFile(dst, src); err != nil {
		return "", err
	}
	_, _ = fmt.Fprintf(stdout, "copied the built-in %s to %s\n", name, dst)
	return id, nil
}

// editConfigFile opens a listed file. With a terminal and an editor the
// editor runs here, as `git commit` runs it. Without one (a keybind, a
// script) the file opens in a window: through kaikid when it runs, so the
// window outlives this command, else started from here.
func editConfigFile(ctx context.Context, id string, in Input, dryRun bool, stdout, stderr io.Writer) error {
	f, err := openableConfigFile(id)
	if dryRun && errors.Is(err, errNothingToOpen) && f.State == fileBuiltin {
		// The dry run of --override: the copy was not made, so say what
		// would open once it is.
		err = nil
	}
	if err != nil {
		return err
	}
	editor := editorFields(os.Getenv)
	inPlace := in.Terminal && editor != nil
	if dryRun {
		return printEditCommand(stdout, f.Path, editor, inPlace)
	}
	if inPlace {
		cmd := exec.CommandContext(ctx, editor[0], append(editor[1:], f.Path)...) //nolint:gosec // G204: the user's own $EDITOR, no shell; the path is a listed file's
		cmd.Stdin, cmd.Stdout, cmd.Stderr = in.Reader, stdout, stderr
		return cmd.Run()
	}
	if used, err := tryDaemonCall(ctx, protocol.MethodConfigOpen, configOpenParams{ID: f.ID}, nil); used {
		return err
	}
	_, err = openConfigFile(f.ID, 0, stderr)
	return err
}

// printEditCommand is the dry run of `edit`: the command, not its effect.
func printEditCommand(stdout io.Writer, path string, editor []string, inPlace bool) error {
	argv := slices.Concat(editor, []string{path})
	if !inPlace {
		var err error
		if argv, err = openerArgv(os.Getenv, path, 0); err != nil {
			return err
		}
	}
	_, _ = fmt.Fprintf(stdout, "would run: %s\n", strings.Join(argv, " "))
	return nil
}
