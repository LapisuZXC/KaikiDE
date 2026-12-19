package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/configs"
)

type defaultBundleFile struct {
	name          string
	embedPath     string
	relConfigPath string
	// loadedByHyprland marks files only the default hyprland.lua loads: they are
	// installed together with it and skipped when the user keeps their own.
	loadedByHyprland bool
}

func defaultBundleFiles() []defaultBundleFile {
	files := []defaultBundleFile{
		{
			name:          "default-hyprland",
			embedPath:     "defaults/hypr/hyprland.lua",
			relConfigPath: filepath.Join("hypr", "hyprland.lua"),
		},
		{
			name:          "default-waybar-config",
			embedPath:     "defaults/waybar/config.jsonc",
			relConfigPath: filepath.Join("waybar", "config.jsonc"),
		},
		{
			name:          "default-waybar-style",
			embedPath:     "defaults/waybar/style.css",
			relConfigPath: filepath.Join("waybar", "style.css"),
		},
		{
			name:          "default-kitty",
			embedPath:     "defaults/kitty/kitty.conf",
			relConfigPath: filepath.Join("kitty", "kitty.conf"),
		},
		{
			name:          "default-tmux",
			embedPath:     "defaults/tmux/tmux.conf",
			relConfigPath: filepath.Join("tmux", "tmux.conf"),
		},
	}
	// Must match the module list in the default hyprland.lua.
	for _, m := range []string{"apps", "kaiki", "system", "windows", "workspaces", "screenshots", "media"} {
		files = append(files, defaultBundleFile{
			name:             "default-keybinds-" + m,
			embedPath:        "defaults/hypr/keybinds/" + m + ".lua",
			relConfigPath:    filepath.Join("hypr", "keybinds", m+".lua"),
			loadedByHyprland: true,
		})
	}
	return files
}

// userKeepsHyprland reports a pre-existing hyprland.lua, decided before any write
// so the default bundle is installed or skipped as a whole.
func (s *Service) userKeepsHyprland() bool {
	_, err := os.Lstat(filepath.Join(s.deps.ConfigDir, "hypr", "hyprland.lua"))
	return err == nil
}

func (s *Service) missingDefaultPaths() []string {
	entries := defaultBundleFiles()
	userHypr := s.userKeepsHyprland()
	out := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.loadedByHyprland && userHypr {
			continue
		}
		dest := filepath.Join(s.deps.ConfigDir, entry.relConfigPath)
		if _, err := os.Lstat(filepath.Clean(dest)); errors.Is(err, fs.ErrNotExist) {
			out = append(out, dest)
		}
	}
	return out
}

func (s *Service) applyDefaultBundle(dryRun bool, rep *ApplyReport) error {
	userHypr := s.userKeepsHyprland()
	for _, entry := range defaultBundleFiles() {
		dest := filepath.Join(s.deps.ConfigDir, entry.relConfigPath)
		if entry.loadedByHyprland && userHypr {
			rep.Actions = append(rep.Actions, ActionResult{
				Name:   entry.name,
				Status: "skipped",
				Path:   dest,
				Detail: "existing hyprland.lua does not load it",
			})
			continue
		}
		_, statErr := os.Lstat(filepath.Clean(dest))
		if statErr == nil {
			rep.Actions = append(rep.Actions, ActionResult{
				Name:   entry.name,
				Status: "skipped",
				Path:   dest,
				Detail: "existing file preserved",
			})
			continue
		}
		if !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("stat default target %s: %w", dest, statErr)
		}
		raw, err := configs.Defaults.ReadFile(entry.embedPath)
		if err != nil {
			return fmt.Errorf("read embedded default %s: %w", entry.embedPath, err)
		}
		if err := writeOrDryRun(entry.name, dest, raw, dryRun, rep); err != nil {
			return err
		}
	}
	return nil
}
