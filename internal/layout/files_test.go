package layout_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/layout"
)

func filesByID(files []layout.File) map[string]layout.File {
	out := map[string]layout.File{}
	for _, f := range files {
		out[f.ID] = f
	}
	return out
}

func TestFilesListsTheFixedSetWithPathsAndSections(t *testing.T) {
	t.Parallel()
	d := layout.Dirs{ConfigRoot: "/c", Config: "/c/kaiki", Cache: "/k/kaiki"}

	files := d.Files([]string{"hyprlock.conf.tmpl", "waybar.css.tmpl"})

	var ids []string
	for _, f := range files {
		ids = append(ids, f.ID)
		if f.Purpose == "" || f.Group == "" || !filepath.IsAbs(f.Path) {
			t.Errorf("%s: incomplete entry %+v", f.ID, f)
		}
		if f.Kind == layout.KindGenerated && f.Instead == "" {
			t.Errorf("%s: a generated file must say what to change instead", f.ID)
		}
	}
	want := []string{
		"theme.json", "anim.json", "fonts.json", "overlay.json", "ui.json", "desktop.json", "notifications.json", "sounds.json",
		"calendar.json", "local.json", "targets.json", "pkg_user.lst",
		"templates/hyprlock.conf.tmpl", "templates/waybar.css.tmpl",
		"hypr/hyprland.lua", "hypr/user.lua",
		"waybar/config.jsonc", "waybar/style.css",
		"hypr/hypridle.conf",
		"hypr/theme.lua", "waybar/theme.css", "kitty/theme.conf", "rofi/theme.rasi", "cache/animations.lua",
	}
	if !slices.Equal(ids, want) {
		t.Errorf("ids = %v\nwant  %v", ids, want)
	}

	by := filesByID(files)
	checks := []struct {
		id, path, group, section string
		kind                     layout.FileKind
	}{
		{"anim.json", "/c/kaiki/anim.json", layout.GroupSettings, "animations", layout.KindUser},
		{"overlay.json", "/c/kaiki/overlay.json", layout.GroupSettings, "clock", layout.KindUser},
		{"fonts.json", "/c/kaiki/fonts.json", layout.GroupSettings, "fonts", layout.KindUser},
		{"local.json", "/c/kaiki/local.json", layout.GroupSettings, "", layout.KindUser},
		{"templates/hyprlock.conf.tmpl", "/c/kaiki/templates/hyprlock.conf.tmpl", layout.GroupTemplates, "", layout.KindTemplate},
		{"hypr/user.lua", "/c/hypr/user.lua", layout.GroupHyprland, "", layout.KindUser},
		{"waybar/config.jsonc", "/c/waybar/config.jsonc", layout.GroupWaybar, "", layout.KindUser},
		{"hypr/hypridle.conf", "/c/hypr/hypridle.conf", layout.GroupIdle, "", layout.KindUser},
		{"hypr/theme.lua", "/c/hypr/theme.lua", layout.GroupGenerated, "", layout.KindGenerated},
		{"cache/animations.lua", "/k/kaiki/animations.lua", layout.GroupGenerated, "animations", layout.KindGenerated},
	}
	for _, c := range checks {
		f := by[c.id]
		if f.Path != c.path || f.Group != c.group || f.Section != c.section || f.Kind != c.kind {
			t.Errorf("%s = %+v, want path %s group %s section %q kind %s", c.id, f, c.path, c.group, c.section, c.kind)
		}
	}
	if by["hypr/hypridle.conf"].Marker != layout.HypridleMarker || by["hypr/hypridle.conf"].Instead == "" {
		t.Errorf("hypridle.conf = %+v, want the deploy marker and what to do instead", by["hypr/hypridle.conf"])
	}
	if by["waybar/config.jsonc"].Format != layout.FormatJSON || by["anim.json"].Format != layout.FormatJSON || by["hypr/user.lua"].Format != "" {
		t.Errorf("formats: waybar %q anim %q user.lua %q", by["waybar/config.jsonc"].Format, by["anim.json"].Format, by["hypr/user.lua"].Format)
	}
}

func TestFilesFindsThemesKeybindsAndGeneratedFilesOnDisk(t *testing.T) {
	t.Parallel()
	d := testDirs(t)
	writeFile(t, filepath.Join(d.Config, "themes", "mine.json"), "{}")
	writeFile(t, filepath.Join(d.Config, "themes", "kage.json"), "{}")
	writeFile(t, filepath.Join(d.Config, "themes", "_draft.json"), "{}")
	writeFile(t, filepath.Join(d.Config, "themes", "theme.schema.json"), "{}")
	writeFile(t, filepath.Join(d.Config, "themes", "notes.txt"), "")
	writeFile(t, filepath.Join(d.Config, "themes", "sub", "deep.json"), "{}")
	writeFile(t, filepath.Join(d.ConfigRoot, "hypr", "keybinds", "kaiki.lua"), "")
	writeFile(t, filepath.Join(d.ConfigRoot, "hypr", "keybinds", "apps.lua"), "")
	writeFile(t, filepath.Join(d.ConfigRoot, "hypr", "keybinds", "README.md"), "")
	writeFile(t, filepath.Join(d.Config, "generated", "hypr-kaiki.lua"), "")

	var ids []string
	for _, f := range d.Files(nil) {
		if f.Group == layout.GroupThemes || f.Group == layout.GroupHyprland || f.Group == layout.GroupGenerated {
			ids = append(ids, f.ID)
		}
	}
	want := []string{
		"themes/kage.json", "themes/mine.json",
		"hypr/hyprland.lua", "hypr/user.lua", "hypr/keybinds/apps.lua", "hypr/keybinds/kaiki.lua",
		"generated/hypr-kaiki.lua", "hypr/theme.lua", "waybar/theme.css", "kitty/theme.conf", "rofi/theme.rasi", "cache/animations.lua",
	}
	if !slices.Equal(ids, want) {
		t.Errorf("ids = %v\nwant  %v", ids, want)
	}
}

func TestFilesWithoutDirsIsEmpty(t *testing.T) {
	t.Parallel()
	if files := (layout.Dirs{}).Files([]string{"x.tmpl"}); len(files) != 0 {
		t.Errorf("files = %+v, want none", files)
	}
}

func TestFilesIDsAreUnique(t *testing.T) {
	t.Parallel()
	d := testDirs(t)
	writeFile(t, filepath.Join(d.Config, "generated", "profile.json"), "{}")
	seen := map[string]bool{}
	for _, f := range d.Files([]string{"a.tmpl"}) {
		if seen[f.ID] {
			t.Errorf("id %q is listed twice", f.ID)
		}
		seen[f.ID] = true
	}
}
