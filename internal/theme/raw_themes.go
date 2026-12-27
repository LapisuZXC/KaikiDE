package theme

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/configs"
)

// rawThemes is every theme definition found: the built-in ones with the
// user's files over them.
type rawThemes struct {
	themes map[string]RawTheme
	// broken holds why a user file could not be read, by its name without
	// .json. One bad file must not take the other themes down with it, so it
	// is an error only for whoever asks for that theme or one extending it.
	broken map[string]error
	// misnamed lists the broken entries whose name is not a theme id: they are
	// shown to the user but can never be selected.
	misnamed []string
}

func (s *Service) loadAllRaw() (rawThemes, error) {
	all, err := s.loadOwnRaw()
	if err != nil {
		return rawThemes{}, err
	}
	// Before kaikid has written them out, themes in use work from the binary.
	moved, err := s.movedInUse(all)
	if err != nil {
		return rawThemes{}, err
	}
	maps.Copy(all.themes, moved)
	return all, nil
}

// loadOwnRaw reads the built-in themes and the user's files.
func (s *Service) loadOwnRaw() (rawThemes, error) {
	all := rawThemes{themes: make(map[string]RawTheme), broken: make(map[string]error)}
	if err := all.addBuiltin(); err != nil {
		return rawThemes{}, err
	}
	if s.deps.UserThemesDir == "" {
		return all, nil
	}
	if _, err := os.Stat(s.deps.UserThemesDir); err != nil {
		return all, nil
	}
	if err := all.addUser(os.DirFS(s.deps.UserThemesDir)); err != nil {
		return rawThemes{}, err
	}
	return all, nil
}

func (r *rawThemes) addBuiltin() error {
	names, err := themeFileNames(configs.Themes, "themes")
	if err != nil {
		return err
	}
	for _, name := range names {
		rt, err := readRawTheme(configs.Themes, "themes/"+name, name)
		if err != nil {
			return err
		}
		r.themes[strings.TrimSuffix(name, ".json")] = rt
	}
	return nil
}

func (r *rawThemes) addUser(fsys fs.FS) error {
	names, err := themeFileNames(fsys, ".")
	if err != nil {
		return err
	}
	for _, name := range names {
		id := strings.TrimSuffix(name, ".json")
		rt, err := readRawTheme(fsys, name, name)
		if err == nil {
			r.themes[id] = rt
			continue
		}
		r.broken[id] = err
		// A broken copy of a built-in theme hides it as a working one does:
		// the built-in in its place would look like the user's edits were lost.
		delete(r.themes, id)
		if validateThemeID(id) != nil {
			r.misnamed = append(r.misnamed, id)
		}
	}
	return nil
}

// ids lists the themes in (Order, ID) order, without the misnamed files.
func (r *rawThemes) ids() []string {
	out := slices.Collect(maps.Keys(r.themes))
	for id := range r.broken {
		if !slices.Contains(r.misnamed, id) {
			out = append(out, id)
		}
	}
	order := func(id string) int {
		if o := r.themes[id].Order; o != nil {
			return *o
		}
		return defaultOrder
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(order(a), order(b)), cmp.Compare(a, b))
	})
	return out
}

// resolve merges the theme with those it extends and fills in what they leave out.
func (r *rawThemes) resolve(id string) (ResolvedTheme, error) {
	merged, err := r.inherit(id, make(map[string]bool))
	if err != nil {
		return ResolvedTheme{}, err
	}
	return normalizeTheme(id, merged)
}

// usable reports whether the theme can be applied.
func (r *rawThemes) usable(id string) bool {
	t, err := r.resolve(id)
	return err == nil && Validate(t).Valid
}

func themeFileNames(fsys fs.FS, dir string) ([]string, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, fmt.Errorf("read themes dir %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && isThemeJSONFile(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func isThemeJSONFile(name string) bool {
	return strings.HasSuffix(name, ".json") && !strings.HasPrefix(name, "_") && !strings.HasSuffix(name, ".schema.json")
}

func readRawTheme(fsys fs.FS, path, name string) (RawTheme, error) {
	id := strings.TrimSuffix(name, ".json")
	if err := validateThemeID(id); err != nil {
		return RawTheme{}, fmt.Errorf("file %q: %w", name, err)
	}
	raw, err := fs.ReadFile(fsys, path)
	if err != nil {
		return RawTheme{}, fmt.Errorf("%w: read %s: %w", ErrInvalidTheme, path, err)
	}
	var rt RawTheme
	if err := json.Unmarshal(raw, &rt); err != nil {
		return RawTheme{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidTheme, path, err)
	}
	if err := validateRawStrings(id, rt); err != nil {
		return RawTheme{}, err
	}
	return rt, nil
}
