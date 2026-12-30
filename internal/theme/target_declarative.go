package theme

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/targets"
)

// ErrInvalidTarget reports malformed targets.json or unsafe declarative target entries.
var ErrInvalidTarget = targets.ErrInvalid

// DeclarativeTargetSpec defines a user-configured theme target in ~/.config/kaiki/targets.json.
type DeclarativeTargetSpec = targets.Spec

type errorTarget struct {
	name string
	err  error
}

func (e errorTarget) Name() string                                          { return e.name }
func (e errorTarget) Available(targetEnv) bool                              { return true }
func (e errorTarget) Apply(context.Context, ResolvedTheme, targetEnv) error { return e.err }

type declarativeTarget struct {
	spec    DeclarativeTargetSpec
	outPath string
	ifPath  string
}

func (d declarativeTarget) Name() string { return d.spec.Name }

func (d declarativeTarget) Available(env targetEnv) bool {
	if d.spec.IfBin != "" && !env.hasBin(d.spec.IfBin) {
		return false
	}
	if d.ifPath != "" && !pathExists(d.ifPath) {
		return false
	}
	return true
}

func (d declarativeTarget) Apply(ctx context.Context, t ResolvedTheme, env targetEnv) error {
	data := newTemplateData(t, env)
	if err := renderAndWrite(env, d.spec.Template, d.outPath, data); err != nil {
		return err
	}
	if len(d.spec.ReloadCmd) > 0 && env.waylandLive && env.deps.Runner != nil {
		// Its exit status says little: pkill fails when the app is not running.
		// One that had to be stopped is worth a word.
		if _, _, err := env.deps.Runner.Run(ctx, d.spec.ReloadCmd[0], d.spec.ReloadCmd[1:]...); errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("reload_cmd: %w", err)
		}
	}
	return nil
}

// stepName names a target in traces and charts; a declared one's own name is
// the user's text and stays out of them.
func stepName(t target) string {
	if _, ok := t.(declarativeTarget); ok {
		return "declared"
	}
	return t.Name()
}

// declarativeTargets validates the user-declared targets of targets.json.
// reserved holds the built-in names, which a declared target may not take.
func declarativeTargets(env targetEnv, specs []DeclarativeTargetSpec, reserved map[string]bool) []target {
	seen := maps.Clone(reserved)
	out := make([]target, 0, len(specs))
	for _, spec := range specs {
		out = append(out, buildDeclarativeTarget(env, spec, seen))
	}
	return out
}

func buildDeclarativeTarget(env targetEnv, spec DeclarativeTargetSpec, seen map[string]bool) target {
	tgt, err := validateDeclarativeSpec(env, spec, seen)
	if err != nil {
		name := fallbackStr(spec.Name, "targets.json")
		return errorTarget{name: name, err: err}
	}
	seen[spec.Name] = true
	return tgt
}

func validateDeclarativeSpec(env targetEnv, spec DeclarativeTargetSpec, seen map[string]bool) (target, error) {
	if !validThemeIDRe.MatchString(spec.Name) {
		return nil, fmt.Errorf("%w: invalid target name %q", ErrInvalidTarget, spec.Name)
	}
	if seen[spec.Name] {
		return nil, fmt.Errorf("%w: duplicate or reserved target name %q", ErrInvalidTarget, spec.Name)
	}
	if !isSafeFilename(spec.Template) {
		return nil, fmt.Errorf("%w: target %q template %q must be a plain filename", ErrInvalidTarget, spec.Name, spec.Template)
	}
	if strings.ContainsAny(spec.IfBin, "\r\n") {
		return nil, fmt.Errorf("%w: target %q if_bin contains newline", ErrInvalidTarget, spec.Name)
	}
	if len(spec.ReloadCmd) > 0 && strings.TrimSpace(spec.ReloadCmd[0]) == "" {
		return nil, fmt.Errorf("%w: target %q reload_cmd[0] must not be empty", ErrInvalidTarget, spec.Name)
	}
	outPath, err := resolveContainedUserPath(env.deps.HomeDir, env.deps.ConfigDir, spec.Output)
	if err != nil {
		return nil, fmt.Errorf("%w: target %q output: %w", ErrInvalidTarget, spec.Name, err)
	}
	ifPath := ""
	if spec.IfPath != "" {
		var expandErr error
		ifPath, expandErr = targets.ExpandPath(env.deps.HomeDir, spec.IfPath)
		if expandErr != nil {
			return nil, fmt.Errorf("%w: target %q if_path: %w", ErrInvalidTarget, spec.Name, expandErr)
		}
	}
	return declarativeTarget{spec: spec, outPath: outPath, ifPath: ifPath}, nil
}

func resolveContainedUserPath(homeDir, configDir, raw string) (string, error) {
	cleaned, err := targets.ExpandPath(homeDir, raw)
	if err != nil {
		return "", err
	}
	roots := allowedUserRoots(homeDir, configDir)
	if !containedInAnyRoot(roots, cleaned) {
		return "", fmt.Errorf("%w: path %q escapes user directories", ErrInvalidTarget, raw)
	}
	anc := deepestExistingAncestor(cleaned)
	resolvedAnc, err := filepath.EvalSymlinks(anc)
	if err != nil {
		return "", fmt.Errorf("%w: resolve symlinks for %q: %w", ErrInvalidTarget, anc, err)
	}
	if !containedInAnyResolvedRoot(roots, resolvedAnc) {
		return "", fmt.Errorf("%w: symlink target %q escapes user directories", ErrInvalidTarget, resolvedAnc)
	}
	return cleaned, nil
}

func allowedUserRoots(homeDir, configDir string) []string {
	var roots []string
	for _, r := range []string{homeDir, configDir} {
		if r != "" {
			roots = append(roots, filepath.Clean(r))
		}
	}
	return roots
}

func containedInAnyRoot(roots []string, target string) bool {
	for _, root := range roots {
		if isStrictSubpath(root, target) {
			return true
		}
	}
	return false
}

func containedInAnyResolvedRoot(roots []string, resolvedTarget string) bool {
	for _, root := range roots {
		resRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		if resolvedTarget == resRoot || isStrictSubpath(resRoot, resolvedTarget) {
			return true
		}
	}
	return false
}

func isStrictSubpath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func deepestExistingAncestor(path string) string {
	cur := path
	for {
		if _, err := os.Lstat(cur); err == nil {
			return cur
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cur
		}
		cur = parent
	}
}
