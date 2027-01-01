package deploy

import (
	"path/filepath"
	"slices"
	"strconv"

	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// stillInForce names what a disabled pack keeps doing. Switching off takes away
// only what has a place of its own; these files are single ones that KaikiDE, the
// session or an app needs, and taking one away would leave nothing in its place.
func (s *Service) stillInForce(rec receipt.Receipt) []InForce {
	var found []InForce
	for _, f := range rec.Files {
		if f.Off && isHyprUserFile(f.Path) && s.inUse(f, nil) {
			found = append(found, InForce{Path: f.Path, Does: "Hyprland loads this file, which is not the one of the pack that is switched off"})
		}
	}
	for _, known := range s.singleFileEffects() {
		if slices.ContainsFunc(rec.Files, func(f receipt.File) bool { return f.Path == known.Path }) {
			found = append(found, known)
		}
	}
	for _, unit := range s.configUnits(rec.Files) {
		found = append(found, InForce{Path: unit, Does: "the app reads it whenever you start it"})
	}
	if passive := countPassive(rec.Files, found); passive > 0 {
		found = append(found, InForce{Does: "its " + strconv.Itoa(passive) + " themes, wallpapers, fonts, cursors and templates can still be used"})
	}
	if len(rec.Lists) > 0 {
		found = append(found, InForce{Does: "its package names stay in your lists"})
	}
	return found
}

func (s *Service) configUnits(files []receipt.File) []string {
	var units []string
	for _, f := range files {
		if f.Module == PackModuleConfig {
			units = union(units, []string{s.configUnit(f.Path)})
		}
	}
	return units
}

// countPassive counts what does nothing until the user picks it.
func countPassive(files []receipt.File, named []InForce) int {
	n := 0
	for _, f := range files {
		if slices.ContainsFunc(named, func(known InForce) bool { return known.Path == f.Path }) {
			continue
		}
		if f.Module == PackModuleThemes || filepath.Ext(f.Path) == ".tmpl" {
			n++
		}
	}
	return n
}

func (s *Service) singleFileEffects() []InForce {
	kaiki := filepath.Join(s.deps.ConfigDir, "kaiki")
	return []InForce{
		{filepath.Join(s.deps.ConfigDir, "hypr", "user.lua"), "Hyprland runs it at every start and reload"},
		{filepath.Join(s.deps.ConfigDir, "waybar", "config.jsonc"), "it is your bar, with the commands of its modules"},
		{filepath.Join(s.deps.ConfigDir, "waybar", "style.css"), "it is the look of your bar"},
		{s.hypridlePath(), "hypridle runs its commands when you are away"},
		{filepath.Join(kaiki, "targets.json"), "every theme switch writes its targets and runs their commands"},
		{filepath.Join(kaiki, "anim.json"), "your animation settings"},
		{filepath.Join(kaiki, "overlay.json"), "your overlay settings"},
		{filepath.Join(kaiki, "ui.json"), "your interface settings"},
		{filepath.Join(kaiki, "desktop.json"), "your desktop settings"},
		{filepath.Join(kaiki, "launcher.json"), "the order and the marks of your launcher"},
		{filepath.Join(kaiki, "notifications.json"), "your notification settings"},
		{filepath.Join(kaiki, "sounds.json"), "your sound settings"},
		{filepath.Join(kaiki, "fonts.json"), "your font settings"},
		{filepath.Join(kaiki, "theme.json"), "your theme settings"},
	}
}
