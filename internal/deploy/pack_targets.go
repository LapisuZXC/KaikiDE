package deploy

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/targets"
)

// packTargetsOp is the op name of the pack's targets.json.
const packTargetsOp = "targets-config"

// packTargetsPaths is where a pack may carry its targets.json; the first one
// found is used.
func packTargetsPaths() []string {
	return []string{filepath.Join("apps", "targets.json"), "targets.json"}
}

// planTargets lists what the targets.json among ops makes every theme switch
// write and run, and the programs whose fonts it changes. The file alone would look like one more setting in the plan,
// while it can name any program and any file in the home directory.
func (s *Service) planTargets(ops []packOp) (plans []TargetPlan, fontApps []string, err error) {
	for _, op := range ops {
		if op.name != packTargetsOp {
			continue
		}
		file, err := parsePackTargets(op.src)
		if err != nil {
			return nil, nil, err
		}
		for _, app := range file.FontApps {
			fontApps = append(fontApps, app.Program)
		}
		for _, spec := range file.Targets {
			output, err := targets.ExpandPath(s.deps.HomeDir, spec.Output)
			if err != nil {
				output = spec.Output
			}
			plans = append(plans, TargetPlan{Name: spec.Name, Output: output, ReloadCmd: spec.ReloadCmd})
		}
	}
	return plans, fontApps, nil
}

// planBuiltinTargets lists the built-in targets the targets.json among ops
// switches. It replaces the user's file whole, so a switch it leaves out goes
// back to the default. The obsidian target writes into the user's vaults, which
// nothing else in the plan would tell.
func (s *Service) planBuiltinTargets(ops []packOp) ([]BuiltinTargetPlan, error) {
	i := slices.IndexFunc(ops, func(op packOp) bool { return op.name == packTargetsOp })
	if i < 0 {
		return nil, nil
	}
	next, err := parsePackTargets(ops[i].src)
	if err != nil {
		return nil, err
	}
	// A present file that is missing or does not parse leaves every switch at
	// its default, as it does at a theme switch.
	var cur targets.File
	if raw, readErr := os.ReadFile(filepath.Clean(ops[i].dst)); readErr == nil {
		cur, _ = targets.Parse(raw)
	}
	names := slices.AppendSeq(slices.Collect(maps.Keys(cur.Builtin)), maps.Keys(next.Builtin))
	slices.Sort(names)
	var plans []BuiltinTargetPlan
	for _, name := range slices.Compact(names) {
		on := next.BuiltinOn(name)
		if on == cur.BuiltinOn(name) {
			continue
		}
		plan := BuiltinTargetPlan{Name: name, On: on}
		if on {
			plan.Writes, _ = targets.OptInWrites(name)
		}
		plans = append(plans, plan)
	}
	return plans, nil
}

// checkPackTargets says for kaiki pack list whether planTargets would accept
// the pack.
func checkPackTargets(rootReal string) error {
	src, found, err := firstSafePackFile(rootReal, packTargetsPaths())
	if err != nil || !found {
		return err
	}
	_, err = parsePackTargets(src)
	return err
}

// parsePackTargets refuses a file it cannot read: what the plan cannot show
// the user cannot agree to.
func parsePackTargets(src string) (targets.File, error) {
	raw, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return targets.File{}, fmt.Errorf("read pack file %s: %w", src, err)
	}
	file, err := targets.Parse(raw)
	if err != nil {
		return targets.File{}, fmt.Errorf("%w: targets.json: %w", ErrInvalidPack, err)
	}
	return file, nil
}
