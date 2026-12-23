package deploy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// packFormatVersion is the newest pack.json "version" this KaikiDE reads.
// Version 2 added wm/hypr/user.d/, the config module and packages/pkg_aur.lst;
// a version 1 pack is read exactly as before, without them.
const packFormatVersion = 2

// canonicalPackModules are the modules of every format version, and all that
// kaiki pack export writes.
func canonicalPackModules() []string {
	return []string{PackModuleThemes, PackModuleWM, PackModuleApps, PackModulePackages}
}

// applyPackModules adds what only a version 2 pack carries. Export writes
// plugins but not config: it cannot tell which of the user's ~/.config
// directories belong in a pack.
func applyPackModules() []string {
	return append(canonicalPackModules(), PackModuleConfig, PackModulePlugins)
}

// exportPackModules are the modules kaiki pack export can write.
func exportPackModules() []string {
	return append(canonicalPackModules(), PackModulePlugins)
}

// isV2Module reports a module only a version 2 pack carries.
func isV2Module(mod string) bool {
	return mod == PackModuleConfig || mod == PackModulePlugins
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

// ParsePackModules normalizes comma-separated module names, of those kaiki
// pack export writes, in canonical order.
func ParsePackModules(raw []string) ([]string, error) {
	return parsePackModules(raw, exportPackModules())
}

func parsePackModules(raw, known []string) ([]string, error) {
	seen := make(map[string]bool)
	for _, item := range raw {
		for part := range strings.SplitSeq(item, ",") {
			name := strings.TrimSpace(strings.ToLower(part))
			if name == "" {
				continue
			}
			if !slices.Contains(known, name) {
				return nil, fmt.Errorf("%w: unknown module %q (supported: %s)", ErrInvalidPack, name, strings.Join(known, ", "))
			}
			seen[name] = true
		}
	}
	if len(seen) == 0 {
		return known, nil
	}
	out := make([]string, 0, len(seen))
	for _, mod := range known {
		if seen[mod] {
			out = append(out, mod)
		}
	}
	return out, nil
}

// rejectLegacyYAMLPack refuses a pack with the YAML files a pack exported by
// 0.1 carried. 0.2 still read them; since 0.3 such a pack is refused as a
// whole, because applying it without its manifest or settings would quietly
// drop them.
func rejectLegacyYAMLPack(rootReal string) error {
	for _, rel := range []string{"pack.yaml", "local.yaml", "targets.yaml", filepath.Join("apps", "targets.yaml")} {
		_, ok, err := safePackFile(rootReal, filepath.Join(rootReal, rel))
		if err != nil {
			return err
		}
		if ok {
			return fmt.Errorf("%w: %s is from a KaikiDE 0.1 pack, and YAML is no longer read: convert it to JSON (%s) or export the pack again", ErrInvalidPack, rel, strings.TrimSuffix(rel, ".yaml")+".json")
		}
	}
	return nil
}

// loadPackManifest reads pack.json.
func loadPackManifest(rootReal string) (PackManifest, bool, error) {
	if err := rejectLegacyYAMLPack(rootReal); err != nil {
		return PackManifest{}, false, err
	}
	manifestPath, ok, err := safePackFile(rootReal, filepath.Join(rootReal, "pack.json"))
	if err != nil || !ok {
		return PackManifest{}, false, err
	}
	m, err := parsePackManifest(manifestPath)
	if err != nil {
		return PackManifest{}, false, err
	}
	return m, true, nil
}

func parsePackManifest(path string) (PackManifest, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return PackManifest{}, fmt.Errorf("%w: read pack.json: %w", ErrInvalidPack, err)
	}
	if err := rejectWallpaperPack(raw); err != nil {
		return PackManifest{}, err
	}
	var m PackManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return PackManifest{}, fmt.Errorf("%w: parse pack.json: %w", ErrInvalidPack, err)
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
	if m.Version < 1 || m.Version > packFormatVersion {
		return fmt.Errorf("%w: unsupported pack manifest version %d (this kaiki reads versions 1 to %d; a newer pack needs a newer kaiki)", ErrInvalidPack, m.Version, packFormatVersion)
	}
	if err := validatePackMetadata(m); err != nil {
		return err
	}
	known := canonicalPackModules()
	if m.Version >= 2 {
		known = applyPackModules()
	}
	for mod, spec := range m.Modules {
		if !slices.Contains(known, mod) {
			return fmt.Errorf("%w: unknown pack manifest module %q for version %d", ErrInvalidPack, mod, m.Version)
		}
		if spec.Strategy != "" && spec.Strategy != packStrategyReplace && spec.Strategy != packStrategyAdditive {
			return fmt.Errorf("%w: invalid strategy %q for module %q", ErrInvalidPack, spec.Strategy, mod)
		}
	}
	return nil
}

func resolveActiveModules(manifest PackManifest, hasManifest bool, requested []string) (map[string]string, []string, error) {
	ordered, err := parsePackModules(requested, applyPackModules())
	if err != nil {
		return nil, nil, err
	}
	active := make(map[string]string, len(ordered))
	enabledList := make([]string, 0, len(ordered))
	for _, mod := range ordered {
		if isV2Module(mod) && !isPackV2(manifest, hasManifest) {
			continue
		}
		override, enabled := resolveManifestModule(manifest, hasManifest, mod)
		if !enabled {
			continue
		}
		active[mod] = override
		enabledList = append(enabledList, mod)
	}
	return active, enabledList, nil
}

// isPackV2 gates what format version 2 added. A pack without a manifest is
// the legacy layout and gets none of it.
func isPackV2(manifest PackManifest, hasManifest bool) bool {
	return hasManifest && manifest.Version >= 2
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
