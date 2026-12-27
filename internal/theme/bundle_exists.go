package theme

import "fmt"

// builtinCopy marks a theme id that is taken by a theme compiled into kaiki,
// so there is no user file to point at.
const builtinCopy = "built-in"

// themeExistsError refuses an import whose theme id is already taken.
//
// A bundle's file name says nothing about the id inside it (an export of the
// built-in Yomi can be saved as any name), so the message leads with the id
// and says where the taken copy lives: the theme panel shows it on one line,
// and a user who reads only its start must still see which theme collided.
type themeExistsError struct {
	id       string
	existing string // a user theme file, or builtinCopy
	bundle   string // base name of the imported archive or directory
}

func (e *themeExistsError) Error() string {
	where := "as a built-in theme"
	if e.existing != builtinCopy {
		where = "at " + e.existing
	}
	return fmt.Sprintf(
		"theme %q already exists %s (bundle %s carries that id); import it under a new id with --as=<id>, add only its wallpapers to yours with --keep, or replace it with --force",
		e.id, where, e.bundle,
	)
}

// Is keeps errors.Is(err, ErrAlreadyExists) working for callers that map
// the refusal, such as the daemon's RPC error codes.
func (e *themeExistsError) Is(target error) bool { return target == ErrAlreadyExists }

// existingThemeCopy reports where id is already defined, or "" when it is
// free. A user file wins over a built-in of the same id because that file is
// what an overwrite backs up and replaces.
func (s *Service) existingThemeCopy(id string) string {
	if path, ok := existingFile(s.deps.UserThemesDir, id+".json"); ok {
		return path
	}
	if isBuiltinTheme(id) {
		return builtinCopy
	}
	return ""
}
