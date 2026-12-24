package app

import (
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/hyprbinds"
	"github.com/LapisuZXC/KaikiDE/internal/layout"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

// readBindPlaces reads the Hyprland files v1/config.open can open. They are
// read anew for every keybind list: a handful of small files costs less than a
// millisecond, and an edit is then seen without anything to invalidate.
func readBindPlaces() menu.BindPlaceFunc {
	dirs := kaikiDirs()
	var sources []hyprbinds.Source
	for _, f := range dirs.Files(nil) {
		if f.Group == layout.GroupHyprland && filepath.Ext(f.Path) == ".lua" {
			sources = append(sources, hyprbinds.Source{Name: f.ID, Path: f.Path})
		}
	}
	index := hyprbinds.ReadIndex(sources, hyprbinds.Modifier(filepath.Join(dirs.ConfigRoot, "hypr")))
	return func(combo, description string) menu.BindPlace {
		place, ok := index.Find(combo, description)
		if !ok {
			return menu.BindPlace{}
		}
		if place.GroupOnly {
			return menu.BindPlace{GroupFile: place.Name}
		}
		return menu.BindPlace{File: place.Name, Line: place.Line}
	}
}
