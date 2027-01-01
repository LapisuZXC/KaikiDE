// Package launcher serves the eye launcher: it reads the desktop entries, puts
// them in an order that stays, gives each a mark, and starts one by its id.
// The shell draws; it never sends a command line.
package launcher

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

var (
	// ErrNoApp is an id no installed application has.
	ErrNoApp = errors.New("no such application")
	// ErrNoProgram is an entry whose program is gone.
	ErrNoProgram = errors.New("the program is not there")
	// ErrNoHyprland is a request only Hyprland can carry out.
	ErrNoHyprland = errors.New("no connection to Hyprland")
	// ErrNoWindow is a window that is not open, or not yet.
	ErrNoWindow = errors.New("no such window")
)

// Hypr is the part of Hyprland's IPC the launcher needs.
type Hypr interface {
	Exec(ctx context.Context, cmd string) error
	Clients(ctx context.Context) ([]hypripc.ClientInfo, error)
}

// Deps configures a Service.
type Deps struct {
	// DataDirs are the XDG data directories, the user's own first.
	DataDirs []string
	// ConfigFile is launcher.json.
	ConfigFile string
	// Locale is the locale of messages, such as "ru_RU.UTF-8".
	Locale string
	// Desktops are the names in $XDG_CURRENT_DESKTOP.
	Desktops []string
	// LookPath finds a program, for the entries that ask for one (TryExec).
	LookPath func(string) (string, error)
	// Hypr starts programs; nil when there is no Hyprland.
	Hypr Hypr
}

// App is one application as the shell draws it.
type App struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Words is what a search looks through besides the name, in lower case.
	Words string `json:"words"`
	Mark  Mark   `json:"mark"`
}

// List is everything the launcher shows.
type List struct {
	Apps  []App    `json:"apps"`
	Lines []Branch `json:"lines"`
	// Problem says why launcher.json is not in effect.
	Problem string `json:"problem,omitempty"`
}

// Window is where a window is, in the layout of all screens.
type Window struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
	// Workspace is the id of the one it came up on, which may be out of sight.
	Workspace int `json:"workspace"`
}

// Service answers the launcher.
type Service struct {
	deps    Deps
	catalog func() (catalog, error)
}

// New returns a Service over deps.
func New(deps Deps) *Service {
	return &Service{deps: deps, catalog: sync.OnceValues(newCatalog)}
}

// CheckConfig says what is wrong with launcher.json, if anything is.
func (s *Service) CheckConfig() error {
	known, err := s.catalog()
	if err != nil {
		return err
	}
	_, err = loadConfig(s.deps.ConfigFile, known.marks)
	return err
}

// Marks lists the names a mark in launcher.json may have.
func (s *Service) Marks() ([]string, error) {
	known, err := s.catalog()
	return slices.Sorted(maps.Keys(known.marks)), err
}

// List returns the applications in their order. A broken launcher.json costs the user's
// own order and is reported in Problem: the launcher must still open.
func (s *Service) List() (List, error) {
	known, err := s.catalog()
	if err != nil {
		return List{}, err
	}
	cfg, err := loadConfig(s.deps.ConfigFile, known.marks)
	out := List{Apps: []App{}, Lines: cfg.Lines}
	if err != nil {
		out.Problem = err.Error()
	}
	if len(out.Lines) == 0 {
		out.Lines = defaultLines()
	}
	for _, e := range known.inOrder(s.entries(), cfg) {
		mark := known.marks[e.mark]
		if own, ok := cfg.Marks[e.id]; ok {
			if mark = own.mark; own.name != "" {
				mark = known.marks[own.name]
			}
		}
		out.Apps = append(out.Apps, App{ID: e.id, Name: e.name, Words: searchWords(e.entry), Mark: mark})
	}
	return out, nil
}

// placed is an entry with its drawing and its place before names decide.
type placed struct {
	entry
	mark string
	rank int
}

// inOrder leaves out the hidden ones and puts the ids in First at the front, the
// rest by kind, then by name. How often something is used plays no part: an eye is
// found by its place.
func (c catalog) inOrder(entries []entry, cfg Config) []placed {
	var out []placed
	for _, e := range entries {
		if slices.Contains(cfg.Hidden, e.id) {
			continue
		}
		mark, rank := c.drawing(e)
		if i := slices.Index(cfg.First, e.id); i >= 0 {
			rank = i
		} else {
			rank += len(cfg.First)
		}
		out = append(out, placed{entry: e, mark: mark, rank: rank})
	}
	slices.SortFunc(out, func(a, b placed) int {
		return cmp.Or(a.rank-b.rank, strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)), strings.Compare(a.id, b.id))
	})
	return out
}

func searchWords(e entry) string {
	words := slices.Concat([]string{e.plain}, e.generic, e.keywords, []string{e.program()})
	words = slices.DeleteFunc(words, func(w string) bool { return w == "" })
	return strings.ToLower(strings.Join(words, "\n"))
}

// entries reads every application that can be shown. Of two entries with one
// id the first directory wins, also when its entry hides the application.
func (s *Service) entries() []entry {
	var out []entry
	seen := map[string]bool{}
	locales := localeSuffixes(s.deps.Locale)
	for _, dir := range s.deps.DataDirs {
		root := filepath.Join(dir, "applications")
		for _, path := range desktopFiles(root) {
			id := entryID(root, path)
			if seen[id] {
				continue
			}
			// An unreadable entry costs itself, not the launcher.
			e, err := readEntry(path, id, locales)
			if err != nil {
				continue
			}
			seen[id] = true
			if s.shown(e) {
				out = append(out, e)
			}
		}
	}
	return out
}

// desktopFiles lists the entries below root, in linked folders too: dotfiles are
// often kept so. A folder that was seen is not entered again, as a link may
// lead back up.
func desktopFiles(root string) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(dir string)
	walk = func(dir string) {
		place, err := filepath.EvalSymlinks(dir)
		if err != nil || seen[place] {
			return
		}
		seen[place] = true
		items, _ := os.ReadDir(dir) // an unreadable folder costs itself
		for _, item := range items {
			path := filepath.Join(dir, item.Name())
			switch {
			case strings.HasSuffix(path, ".desktop"):
				out = append(out, path)
			case item.IsDir() || item.Type()&fs.ModeSymlink != 0:
				walk(path)
			}
		}
	}
	walk(root)
	return out
}

// entryID is the desktop file ID: the path below applications/, with dashes.
func entryID(root, path string) string {
	rel := strings.TrimPrefix(strings.TrimPrefix(path, root), string(filepath.Separator))
	return strings.TrimSuffix(strings.ReplaceAll(rel, string(filepath.Separator), "-"), ".desktop")
}

func readEntry(path, id string, locales []string) (entry, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return entry{}, err
	}
	defer func() { _ = f.Close() }()
	return parseEntry(id, path, f, locales)
}

func (s *Service) shown(e entry) bool {
	if !e.shownIn(s.deps.Desktops) {
		return false
	}
	if e.tryExec == "" || s.deps.LookPath == nil {
		return true
	}
	_, err := s.deps.LookPath(e.tryExec)
	return err == nil
}

// Launch starts an installed application. Hyprland starts it, as it does for a
// keybind, so that it outlives both kaikid and the shell.
func (s *Service) Launch(ctx context.Context, id string) error {
	if s.deps.Hypr == nil {
		return ErrNoHyprland
	}
	entries := s.entries()
	i := slices.IndexFunc(entries, func(e entry) bool { return e.id == id })
	if i < 0 {
		return fmt.Errorf("%w: %s", ErrNoApp, id)
	}
	// Hyprland does not say that there was nothing to run. Only a full path is
	// checked: its $PATH may be another one than ours.
	if program := entries[i].argv[0]; filepath.IsAbs(program) && s.deps.LookPath != nil {
		if _, err := s.deps.LookPath(program); err != nil {
			return fmt.Errorf("%w: %s", ErrNoProgram, program)
		}
	}
	return s.deps.Hypr.Exec(ctx, shellCommand(entries[i]))
}

// terminal is the one KaikiDE ships.
const terminal = "kitty"

// shellCommand is the entry as one line for the shell Hyprland runs it with.
func shellCommand(e entry) string {
	argv := e.argv
	if e.terminal {
		argv = append([]string{terminal}, argv...)
	}
	words := make([]string, len(argv))
	for i, a := range argv {
		words[i] = quote(a)
	}
	cmd := "exec " + strings.Join(words, " ")
	if e.dir != "" {
		cmd = "cd " + quote(e.dir) + " && " + cmd
	}
	return cmd
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./:=@%+,-]+$`)

func quote(s string) string {
	if plainWord.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Window says where a window is, so that the chosen eye can go there.
func (s *Service) Window(ctx context.Context, address string) (Window, error) {
	if s.deps.Hypr == nil {
		return Window{}, ErrNoHyprland
	}
	clients, err := s.deps.Hypr.Clients(ctx)
	if err != nil {
		return Window{}, err
	}
	for _, c := range clients {
		if c.Address == address {
			return Window{X: c.At[0], Y: c.At[1], Width: c.Size[0], Height: c.Size[1], Workspace: c.Workspace.ID}, nil
		}
	}
	return Window{}, fmt.Errorf("%w: %s", ErrNoWindow, address)
}
