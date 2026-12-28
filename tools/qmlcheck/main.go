// Command qmlcheck runs qmllint over the QML files it is given and fails on
// findings that its baseline does not list. The shell is older than this check:
// the baseline holds what was there, so new code is held to the rules without
// rewriting the old panels first.
package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	categorySyntax      = "syntax"
	categoryUnqualified = "unqualified"
)

// lintLimit is far above the few seconds qmllint needs for the whole shell.
const lintLimit = 2 * time.Minute

var (
	errMissing    = errors.New("not found")
	errNoFiles    = errors.New("no QML files given")
	errIncomplete = errors.New("qmllint did not report on every file")
	errSyntax     = errors.New("syntax error")
	errFresh      = errors.New("new findings above: fix them, or add them with \"make qml-baseline\" and say why in the pull request")
)

type options struct {
	qmllint  string
	baseline string
	files    []string
	write    bool
	require  bool
}

// report is the part of "qmllint --json" that the check reads.
type report struct {
	Files []fileReport `json:"files"`
}

type fileReport struct {
	Filename string    `json:"filename"`
	Warnings []warning `json:"warnings"`
}

type warning struct {
	ID          string       `json:"id"`
	Line        int          `json:"line"`
	Column      int          `json:"column"`
	Message     string       `json:"message"`
	Suggestions []suggestion `json:"suggestions"`
}

type suggestion struct {
	Message string `json:"message"`
}

// key names a finding by the word it points at, not by its line, so edits
// elsewhere in the file do not make an old finding look new.
type key struct {
	File, Category, Name string
}

type finding struct {
	key
	line, column int
	message      string
}

func main() {
	var o options
	flag.StringVar(&o.qmllint, "qmllint", "/usr/lib/qt6/bin/qmllint", "qmllint of the Qt that has Quickshell")
	flag.StringVar(&o.baseline, "baseline", "tools/qmlcheck/baseline.txt", "file with the known findings")
	flag.BoolVar(&o.write, "write", false, "write the baseline from the current findings")
	flag.BoolVar(&o.require, "require", false, "fail when qmllint or Quickshell is missing")
	flag.Parse()
	o.files = flag.Args()
	if err := run(os.Stdout, o); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "qmlcheck:", err)
		os.Exit(1)
	}
}

func run(out io.Writer, o options) error {
	if missing := missingTool(o.qmllint); missing != "" {
		if o.require || o.write {
			return fmt.Errorf("%s: %w", missing, errMissing)
		}
		_, err := fmt.Fprintf(out, "qmlcheck: SKIPPED, %s not found; the arch-clean check in CI runs it\n", missing)
		return err
	}
	if len(o.files) == 0 {
		return errNoFiles
	}
	r, err := lint(o.qmllint, o.files)
	if err != nil {
		return err
	}
	now, err := findings(r, func(name string) ([]byte, error) { return os.ReadFile(filepath.Clean(name)) })
	if err != nil {
		return err
	}
	if o.write {
		return writeBaseline(out, o.baseline, now)
	}
	raw, err := os.ReadFile(o.baseline)
	if err != nil {
		return err
	}
	known, err := parseBaseline(raw)
	if err != nil {
		return err
	}
	return judge(out, len(o.files), now, known)
}

// missingTool names what the check cannot run without. Without the types of
// Quickshell every file that imports it would be full of false findings.
func missingTool(qmllint string) string {
	quickshell := filepath.Join(filepath.Dir(qmllint), "..", "qml", "Quickshell", "qmldir")
	for _, path := range []string{qmllint, quickshell} {
		if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
			return path
		}
	}
	return ""
}

func lint(qmllint string, files []string) (report, error) {
	var stdout, stderr bytes.Buffer
	args := append([]string{"--ignore-settings", "--json", "-"}, files...)
	ctx, cancel := context.WithTimeout(context.Background(), lintLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, qmllint, args...) //nolint:gosec // G204: the developer names the binary.
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	var r report
	// qmllint may exit with an error for findings, so the report decides.
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		return r, fmt.Errorf("qmllint gave no report: %w: %s", errors.Join(runErr, err), stderr.String())
	}
	if len(r.Files) != len(files) {
		return r, fmt.Errorf("%w: %d of %d: %s", errIncomplete, len(r.Files), len(files), stderr.String())
	}
	return r, nil
}

func findings(r report, read func(string) ([]byte, error)) ([]finding, error) {
	var all []finding
	for _, f := range r.Files {
		raw, err := read(f.Filename)
		if err != nil {
			return nil, err
		}
		lines := strings.Split(string(raw), "\n")
		for _, w := range f.Warnings {
			if isOuterID(w) {
				continue
			}
			all = append(all, finding{
				key:    key{f.Filename, w.ID, wordAt(lines, w.Line, w.Column)},
				line:   w.Line,
				column: w.Column, message: w.Message,
			})
		}
	}
	return all, nil
}

// isOuterID tells an id of an enclosing component from an unknown name. Such an
// id resolves at run time; qmllint gives itself away by suggesting the pragma.
func isOuterID(w warning) bool {
	return w.ID == categoryUnqualified && slices.ContainsFunc(w.Suggestions, func(s suggestion) bool {
		return strings.Contains(s.Message, "ComponentBehavior: Bound")
	})
}

var word = regexp.MustCompile(`^[\w.$]+`)

func wordAt(lines []string, line, column int) string {
	if line < 1 || line > len(lines) || column < 1 {
		return "-"
	}
	units := utf16.Encode([]rune(lines[line-1])) // Qt counts columns in UTF-16.
	if column > len(units) {
		return "-"
	}
	name := word.FindString(string(utf16.Decode(units[column-1:])))
	name, _, _ = strings.Cut(name, ".")
	return cmp.Or(name, "-")
}

// count counts the findings per key. An unknown name counts once however often
// a file uses it: one more use of a known name is not a new problem.
func count(all []finding) map[key]int {
	n := map[key]int{}
	for _, f := range all {
		if f.Category == categoryUnqualified {
			n[f.key] = 1
		} else {
			n[f.key]++
		}
	}
	return n
}

// compare returns the findings beyond the baseline and how many are gone from
// it. Of several alike it cannot tell which one is new, so it returns them all.
func compare(all []finding, known map[key]int) (fresh []finding, fixed int) {
	now := count(all)
	for _, f := range all {
		if now[f.key] > known[f.key] {
			fresh = append(fresh, f)
		}
	}
	for k, n := range known {
		fixed += max(0, n-now[k])
	}
	return fresh, fixed
}

func judge(out io.Writer, files int, now []finding, known map[key]int) error {
	fresh, fixed := compare(now, known)
	for _, f := range fresh {
		message, _, _ := strings.Cut(f.message, "\n")
		_, _ = fmt.Fprintf(out, "%s:%d:%d: %s (%s) [%s]; known: %d\n",
			f.File, f.line, f.column, message, f.Name, f.Category, known[f.key])
	}
	if len(fresh) > 0 {
		return errFresh
	}
	if fixed > 0 {
		_, _ = fmt.Fprintf(out, "qmlcheck: %d known findings are gone; run \"make qml-baseline\" to keep it that way\n", fixed)
	}
	_, err := fmt.Fprintf(out, "qmlcheck: %d files, no new findings\n", files)
	return err
}

func writeBaseline(out io.Writer, path string, now []finding) error {
	for _, f := range now {
		if f.Category == categorySyntax {
			return fmt.Errorf("%s:%d:%d: %w: %s", f.File, f.line, f.column, errSyntax, f.message)
		}
	}
	known := count(now)
	if err := os.WriteFile(path, formatBaseline(known), 0o644); err != nil { //nolint:gosec // G306: a source file of the repository.
		return err
	}
	_, err := fmt.Fprintf(out, "qmlcheck: wrote %d entries to %s\n", len(known), path)
	return err
}

func formatBaseline(known map[key]int) []byte {
	var b bytes.Buffer
	b.WriteString("# Written by \"make qml-baseline\"; it should only get shorter.\n# file category name count\n")
	keys := slices.SortedFunc(maps.Keys(known), func(a, b key) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Category, b.Category), cmp.Compare(a.Name, b.Name))
	})
	for _, k := range keys {
		fmt.Fprintf(&b, "%s %s %s %d\n", k.File, k.Category, k.Name, known[k])
	}
	return b.Bytes()
}

func parseBaseline(raw []byte) (map[key]int, error) {
	known := map[key]int{}
	for i, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var k key
		var n int
		if _, err := fmt.Sscanf(line, "%s %s %s %d", &k.File, &k.Category, &k.Name, &n); err != nil {
			return nil, fmt.Errorf("baseline line %d: %w", i+1, err)
		}
		known[k] = n
	}
	return known, nil
}
