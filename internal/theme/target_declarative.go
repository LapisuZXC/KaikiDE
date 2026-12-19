package theme

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ErrInvalidTarget reports malformed targets.yaml or unsafe declarative target entries.
var ErrInvalidTarget = errors.New("invalid declarative target")

type declarativeTargetsFile struct {
	Targets []DeclarativeTargetSpec `yaml:"targets"`
}

// DeclarativeTargetSpec defines a user-configured theme target in ~/.config/kaiki/targets.yaml.
type DeclarativeTargetSpec struct {
	Name      string   `yaml:"name"`
	Template  string   `yaml:"template"`
	Output    string   `yaml:"output"`
	IfBin     string   `yaml:"if_bin,omitempty"`
	IfPath    string   `yaml:"if_path,omitempty"`
	ReloadCmd []string `yaml:"reload_cmd,omitempty"`
}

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
		_, _, _ = env.deps.Runner.Run(ctx, d.spec.ReloadCmd[0], d.spec.ReloadCmd[1:]...)
	}
	return nil
}

func loadDeclarativeTargets(env targetEnv, builtIn map[string]bool) []target {
	if env.deps.ConfigDir == "" {
		return nil
	}
	cfgPath := filepath.Join(env.deps.ConfigDir, "kaiki", "targets.yaml")
	raw, err := os.ReadFile(filepath.Clean(cfgPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return []target{errorTarget{name: "targets.yaml", err: fmt.Errorf("%w: read %s: %w", ErrInvalidTarget, cfgPath, err)}}
	}
	var file declarativeTargetsFile
	if err := yaml.Unmarshal(raw, &file); err != nil {
		return []target{errorTarget{name: "targets.yaml", err: fmt.Errorf("%w: parse %s: %w", ErrInvalidTarget, cfgPath, err)}}
	}
	seen := maps.Clone(builtIn)
	out := make([]target, 0, len(file.Targets))
	for _, spec := range file.Targets {
		out = append(out, buildDeclarativeTarget(env, spec, seen))
	}
	return out
}

func buildDeclarativeTarget(env targetEnv, spec DeclarativeTargetSpec, seen map[string]bool) target {
	tgt, err := validateDeclarativeSpec(env, spec, seen)
	if err != nil {
		name := fallbackStr(spec.Name, "targets.yaml")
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
		ifPath, expandErr = expandUserPath(env.deps.HomeDir, spec.IfPath)
		if expandErr != nil {
			return nil, fmt.Errorf("%w: target %q if_path: %w", ErrInvalidTarget, spec.Name, expandErr)
		}
	}
	return declarativeTarget{spec: spec, outPath: outPath, ifPath: ifPath}, nil
}

func expandUserPath(homeDir, raw string) (string, error) {
	if raw == "" || strings.ContainsAny(raw, "\r\n") {
		return "", fmt.Errorf("%w: empty or multi-line path", ErrInvalidTarget)
	}
	if raw == "~" || strings.HasPrefix(raw, "~/") {
		if homeDir == "" {
			return "", fmt.Errorf("%w: cannot expand ~ without HomeDir", ErrInvalidTarget)
		}
		return filepath.Clean(filepath.Join(homeDir, strings.TrimPrefix(raw, "~"))), nil
	}
	if !filepath.IsAbs(raw) {
		return "", fmt.Errorf("%w: path %q must be absolute or start with ~/", ErrInvalidTarget, raw)
	}
	return filepath.Clean(raw), nil
}

func resolveContainedUserPath(homeDir, configDir, raw string) (string, error) {
	cleaned, err := expandUserPath(homeDir, raw)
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
