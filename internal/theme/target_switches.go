package theme

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// offDetail is what a target switched off in targets.json reports next to "skipped".
const offDetail = "off in targets.json"

// targetsFile is ~/.config/kaiki/targets.json: switches for the built-in
// targets and the targets the user declares.
type targetsFile struct {
	Builtin map[string]bool         `json:"builtin"`
	Targets []DeclarativeTargetSpec `json:"targets"`
}

// offTarget stands in for a built-in target the user has not switched on, so
// the report still lists it and says why nothing was written.
type offTarget struct{ name string }

func (o offTarget) Name() string                                          { return o.name }
func (o offTarget) Available(targetEnv) bool                              { return false }
func (o offTarget) Apply(context.Context, ResolvedTheme, targetEnv) error { return nil }

// isOptInTarget names the built-in targets that stay off until targets.json
// switches them on. They reach into an app's own data (every Obsidian vault)
// or write a theme the user must still load by hand, so a fresh install does
// neither unasked.
func isOptInTarget(name string) bool {
	switch name {
	case "obsidian", "telegram", "chromium":
		return true
	default:
		return false
	}
}

// userTargets applies targets.json to a list of built-in targets: those that
// are off are replaced by an offTarget, and the declared targets follow. A
// file that cannot be read leaves the defaults in place and is reported as a
// failed "targets.json" entry, so a typo never switches an opt-in target on.
func userTargets(env targetEnv, builtIns []target) []target {
	file, fileErr := readTargetsFile(env)
	reserved := make(map[string]bool)
	for _, tgt := range allTargets() {
		reserved[tgt.Name()] = true
	}

	out := switchBuiltins(file, builtIns)
	if fileErr != nil {
		return append(out, errorTarget{name: "targets.json", err: fileErr})
	}
	if unknown := unknownBuiltinNames(file.Builtin, reserved); len(unknown) > 0 {
		out = append(out, errorTarget{name: "targets.json", err: fmt.Errorf(
			"%w: unknown built-in target %s under \"builtin\"", ErrInvalidTarget, strings.Join(unknown, ", "))})
	}
	return append(out, declarativeTargets(env, file.Targets, reserved)...)
}

// switchBuiltins replaces the built-in targets that are off with an offTarget.
func switchBuiltins(file targetsFile, builtIns []target) []target {
	out := make([]target, 0, len(builtIns))
	for _, tgt := range builtIns {
		on, set := file.Builtin[tgt.Name()]
		if !set {
			on = !isOptInTarget(tgt.Name())
		}
		if !on {
			tgt = offTarget{name: tgt.Name()}
		}
		out = append(out, tgt)
	}
	return out
}

func unknownBuiltinNames(switches, known map[string]bool) []string {
	var unknown []string
	for name := range switches {
		if !known[name] {
			unknown = append(unknown, fmt.Sprintf("%q", name))
		}
	}
	slices.Sort(unknown)
	return unknown
}

func readTargetsFile(env targetEnv) (targetsFile, error) {
	if env.deps.ConfigDir == "" {
		return targetsFile{}, nil
	}
	cfgPath := filepath.Join(env.deps.ConfigDir, "kaiki", "targets.json")
	raw, err := os.ReadFile(filepath.Clean(cfgPath))
	if errors.Is(err, os.ErrNotExist) {
		return targetsFile{}, nil
	}
	if err != nil {
		return targetsFile{}, fmt.Errorf("%w: read %s: %w", ErrInvalidTarget, cfgPath, err)
	}
	var file targetsFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return targetsFile{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidTarget, cfgPath, err)
	}
	return file, nil
}
