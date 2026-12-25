package app

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

var (
	barModuleLine = regexp.MustCompile(`^\s*"([^"]+)"\s*:\s*\{`)
	barActionLine = regexp.MustCompile(`^\s*"(on-[a-z-]+)"\s*:\s*"((?:[^"\\]|\\.)*)"`)
)

// barCallsTo names the lines of the Waybar config that call an off part from
// a cell that stays, like the click on the clock. The part's own cell hides
// itself. The file is the user's: it is read line by line for this note only.
func barCallsTo(part feature.Part) []string {
	path := waybarConfigPath()
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil
	}
	own := func(module string) bool {
		for _, cell := range part.BarCells {
			if module == "custom/"+cell {
				return true
			}
		}
		return false
	}
	var calls []string
	module := ""
	for i, line := range strings.Split(string(raw), "\n") {
		if m := barModuleLine.FindStringSubmatch(line); m != nil {
			module = m[1]
		}
		if m := barActionLine.FindStringSubmatch(line); m != nil && !own(module) && part.Runs(m[2]) {
			calls = append(calls, fmt.Sprintf("%s of %q in %s:%d", m[1], module, path, i+1))
		}
	}
	return calls
}
