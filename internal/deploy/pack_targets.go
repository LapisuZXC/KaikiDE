package deploy

import (
	"fmt"
	"os"
	"path/filepath"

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
// write and run. The file alone would look like one more setting in the plan,
// while it can name any program and any file in the home directory.
func (s *Service) planTargets(ops []packOp) ([]TargetPlan, error) {
	var plans []TargetPlan
	for _, op := range ops {
		if op.name != packTargetsOp {
			continue
		}
		file, err := parsePackTargets(op.src)
		if err != nil {
			return nil, err
		}
		for _, spec := range file.Targets {
			output, err := targets.ExpandPath(s.deps.HomeDir, spec.Output)
			if err != nil {
				output = spec.Output
			}
			plans = append(plans, TargetPlan{Name: spec.Name, Output: output, ReloadCmd: spec.ReloadCmd})
		}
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
