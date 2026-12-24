package deploy

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// hyprUserDir is the directory in ~/.config/hypr that hyprland.lua loads whole.
	hyprUserDir = "user.d"
	// hyprUserDirRel is where a version 2 pack keeps its own Hyprland file.
	// wm/hypr/user.lua is one file that every pack replaced in turn; here each
	// pack adds a file under its own name and they all load.
	hyprUserDirRel = "wm/hypr/" + hyprUserDir
)

// hyprUserDirOp names the plan action of one such file.
const hyprUserDirOp = "hypr-user-d"

// hyprUserFileName is what the loader in the default hyprland.lua accepts.
// The name ends up in a shell listing and a Lua path there, so it is kept to
// characters that need no quoting in either.
var hyprUserFileName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*\.lua$`)

func (s *Service) collectHyprUserDirOps(rootReal string) ([]packOp, error) {
	dirReal, entries, ok, err := readSafePackDir(rootReal, filepath.FromSlash(hyprUserDirRel))
	if err != nil || !ok {
		return nil, err
	}
	var ops []packOp
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && e.Type().IsRegular() {
			continue
		}
		// A file the loader would never run is refused, not installed as
		// dead weight the author believes is active.
		if !e.Type().IsRegular() || !hyprUserFileName.MatchString(name) {
			return nil, fmt.Errorf("%w: %s/%q: only regular files named with lowercase letters, digits, '_' and '-' and ending in .lua belong here", ErrInvalidPack, hyprUserDirRel, name)
		}
		src, found, err := safePackFile(rootReal, filepath.Join(dirReal, name))
		if err != nil {
			return nil, err
		}
		if found {
			ops = append(ops, packOp{
				name:     hyprUserDirOp,
				module:   PackModuleWM,
				strategy: packStrategyAdditive,
				src:      src,
				dst:      filepath.Join(s.deps.ConfigDir, "hypr", hyprUserDir, name),
			})
		}
	}
	return ops, nil
}

// hyprUserDirNote warns when the user's hyprland.lua would never run the
// file: only the default one (or one that copied its loader) reads user.d/.
// Without a hyprland.lua there is nothing to warn about, kaiki deploy apply
// installs the default.
func (s *Service) hyprUserDirNote() string {
	path := filepath.Join(s.deps.ConfigDir, "hypr", "hyprland.lua")
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil || bytes.Contains(raw, []byte("user.d")) {
		return ""
	}
	return fmt.Sprintf("%s does not load hypr/user.d/*.lua, so this pack's Hyprland file will not run: add the user.d loader from the default hyprland.lua (docs/deploy.md, \"Pack format\")", path)
}

// v1LeftoverNotes names the version 2 parts found in a pack that is not
// version 2. They are not read, as an older kaiki would not read them, and
// saying so beats a pack that silently does less than its author meant.
func v1LeftoverNotes(rootReal string) []string {
	var notes []string
	for _, part := range []struct {
		rel string
		dir bool
	}{{packConfigDir, true}, {hyprUserDirRel, true}, {pkgAURListRel, false}, {packPluginsDir, true}} {
		info, err := os.Lstat(filepath.Join(rootReal, filepath.FromSlash(part.rel)))
		if err != nil || info.IsDir() != part.dir {
			continue
		}
		shown := part.rel
		if part.dir {
			shown += "/"
		}
		notes = append(notes, fmt.Sprintf(`%s is not applied: only a pack with "version": 2 in pack.json carries it`, shown))
	}
	return notes
}
