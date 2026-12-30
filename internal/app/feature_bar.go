package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

var (
	barModuleLine = regexp.MustCompile(`^\s*"([^"]+)"\s*:\s*\{`)
	barActionLine = regexp.MustCompile(`^\s*"(on-[a-z-]+)"\s*:\s*"((?:[^"\\]|\\.)*)"`)
	barExecLine   = regexp.MustCompile(`^\s*"exec"\s*:\s*"(?:[^"]*[/\s])?kaiki waybar ([a-z]+)[\s"]`)
)

// barCallsTo names the lines of the Waybar config that call an off part from
// a cell that stays, like the click on the clock. A cell filled by the part's
// own kaiki waybar module hides itself. The file is the user's: it is read line by line for this note only.
func barCallsTo(part feature.Part) []string {
	path := waybarConfigPath()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil
	}
	lines := strings.Split(string(raw), "\n")
	own := cellsOf(part, lines)
	var calls []string
	module := ""
	for i, line := range lines {
		if m := barModuleLine.FindStringSubmatch(line); m != nil {
			module = m[1]
		}
		if m := barActionLine.FindStringSubmatch(line); m != nil && !own[module] && part.Runs(m[2]) {
			calls = append(calls, fmt.Sprintf("%s of %q in %s:%d", m[1], module, path, i+1))
		}
	}
	return calls
}

// cellsOf are the modules of the Waybar config that a bar cell of the part
// fills. One with a fixed text, as the apps button had it before 0.6, is not
// among them.
func cellsOf(part feature.Part, lines []string) map[string]bool {
	own := map[string]bool{}
	module := ""
	for _, line := range lines {
		if m := barModuleLine.FindStringSubmatch(line); m != nil {
			module = m[1]
		}
		if m := barExecLine.FindStringSubmatch(line); m != nil && slices.Contains(part.BarCells, m[1]) {
			own[module] = true
		}
	}
	return own
}
