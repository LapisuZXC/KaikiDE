package deploy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

func canonicalPackModules() []string {
	return []string{PackModuleThemes, PackModuleWM, PackModuleApps, PackModulePackages}
}

func isValidPackModule(mod string) bool {
	switch mod {
	case PackModuleThemes, PackModuleWM, PackModuleApps, PackModulePackages:
		return true
	default:
		return false
	}
}

func defaultModuleStrategy(mod string) string {
	switch mod {
	case PackModuleWM, PackModuleApps:
		return packStrategyReplace
	case PackModuleThemes, PackModulePackages:
		return packStrategyAdditive
	default:
		return packStrategyAdditive
	}
}

// ParsePackModules normalizes comma-separated module names in canonical order.
func ParsePackModules(raw []string) ([]string, error) {
	seen := make(map[string]bool)
	for _, item := range raw {
		for part := range strings.SplitSeq(item, ",") {
			name := strings.TrimSpace(strings.ToLower(part))
			if name == "" {
				continue
			}
			if !isValidPackModule(name) {
				return nil, fmt.Errorf("%w: unknown module %q (supported: themes, wm, apps, packages)", ErrInvalidPack, name)
			}
			seen[name] = true
		}
	}
	if len(seen) == 0 {
		return canonicalPackModules(), nil
	}
	out := make([]string, 0, len(seen))
	for _, mod := range canonicalPackModules() {
		if seen[mod] {
			out = append(out, mod)
		}
	}
	return out, nil
}

// loadPackManifest reads pack.json, or pack.yaml from a pack exported by 0.1.
func loadPackManifest(rootReal string) (PackManifest, bool, error) {
	for _, name := range []string{"pack.json", "pack.yaml"} {
		manifestPath, ok, err := safePackFile(rootReal, filepath.Join(rootReal, name))
		if err != nil {
			return PackManifest{}, false, err
		}
		if !ok {
			continue
		}
		m, err := parsePackManifest(manifestPath, name)
		if err != nil {
			return PackManifest{}, false, err
		}
		return m, true, nil
	}
	return PackManifest{}, false, nil
}

func parsePackManifest(path, name string) (PackManifest, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return PackManifest{}, fmt.Errorf("%w: read %s: %w", ErrInvalidPack, name, err)
	}
	var m PackManifest
	if name == "pack.json" {
		if err := rejectWallpaperPack(raw); err != nil {
			return PackManifest{}, err
		}
		err = json.Unmarshal(raw, &m)
	} else {
		err = yaml.Unmarshal(raw, &m)
	}
	if err != nil {
		return PackManifest{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidPack, name, err)
	}
	if err := validatePackManifest(m); err != nil {
		return PackManifest{}, err
	}
	return m, nil
}

// rejectWallpaperPack refuses the pack.json of a theme repository's wallpaper
// pack. Both kinds of pack use that file name; a wallpaper pack's names a
// "theme", a config pack's never does, so a wallpaper pack never applies as an
// empty config pack and the error says which command it is for.
func rejectWallpaperPack(raw []byte) error {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return fmt.Errorf("%w: parse pack.json: %w", ErrInvalidPack, err)
	}
	if _, ok := keys["theme"]; ok {
		return fmt.Errorf("%w: pack.json has \"theme\", so it is a wallpaper pack: import it with kaiki theme import (a config pack has \"version\" and no \"theme\")", ErrInvalidPack)
	}
	return nil
}

func validatePackManifest(m PackManifest) error {
	if m.Version != 1 {
		return fmt.Errorf("%w: unsupported pack manifest version %d (want 1)", ErrInvalidPack, m.Version)
	}
	if err := validatePackMetadata(m); err != nil {
		return err
	}
	for mod, spec := range m.Modules {
		if !isValidPackModule(mod) {
			return fmt.Errorf("%w: unknown pack manifest module %q", ErrInvalidPack, mod)
		}
		if spec.Strategy != "" && spec.Strategy != packStrategyReplace && spec.Strategy != packStrategyAdditive {
			return fmt.Errorf("%w: invalid strategy %q for module %q", ErrInvalidPack, spec.Strategy, mod)
		}
	}
	return nil
}

func resolveActiveModules(manifest PackManifest, hasManifest bool, requested []string) (map[string]string, []string, error) {
	ordered, err := ParsePackModules(requested)
	if err != nil {
		return nil, nil, err
	}
	active := make(map[string]string, len(ordered))
	enabledList := make([]string, 0, len(ordered))
	for _, mod := range ordered {
		override, enabled := resolveManifestModule(manifest, hasManifest, mod)
		if !enabled {
			continue
		}
		active[mod] = override
		enabledList = append(enabledList, mod)
	}
	return active, enabledList, nil
}

func resolveManifestModule(manifest PackManifest, hasManifest bool, mod string) (string, bool) {
	if !hasManifest {
		return "", true
	}
	spec, ok := manifest.Modules[mod]
	if !ok {
		return "", true
	}
	if spec.Enabled != nil && !*spec.Enabled {
		return "", false
	}
	if spec.Strategy != "" && spec.Strategy != defaultModuleStrategy(mod) {
		return spec.Strategy, true
	}
	return "", true
}

func defaultPackManifest(name, desc string, modules []string) PackManifest {
	m := PackManifest{
		Version:     1,
		Name:        name,
		Description: desc,
		Modules:     make(map[string]PackModuleSpec, len(modules)),
	}
	for _, mod := range modules {
		enabled := true
		m.Modules[mod] = PackModuleSpec{
			Enabled:  &enabled,
			Strategy: defaultModuleStrategy(mod),
		}
	}
	return m
}
