package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
	"github.com/LapisuZXC/KaikiDE/internal/feature"
	"github.com/LapisuZXC/KaikiDE/internal/launcher"
	"github.com/LapisuZXC/KaikiDE/internal/layout"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// The states of a listed file.
const (
	fileMissing    = "missing"    // not there: the defaults apply
	fileYours      = "yours"      // the user's, and it parses
	fileGenerated  = "generated"  // KaikiDE rewrites it
	fileBroken     = "broken"     // there, but it does not parse
	fileBuiltin    = "built-in"   // a template nobody has overridden
	fileOverridden = "overridden" // a template the user replaced
)

// configFile is a listed file with what was found on disk.
type configFile struct {
	layout.File
	State string `json:"state"`
	// Error is why a broken file does not parse.
	Error string `json:"error,omitempty"`
	// ShadowsBuiltin marks a user theme that replaces a built-in one.
	ShadowsBuiltin bool `json:"shadows_builtin,omitempty"`
}

// configFilesResult is the `v1/config.files` reply and `kaiki config files --json`.
type configFilesResult struct {
	Groups []layout.FileGroup `json:"groups"`
	Files  []configFile       `json:"files"`
	// OpensWith names the program `v1/config.open` would start, or is empty
	// when there is none.
	OpensWith string `json:"opens_with"`
}

// listConfigFiles describes every listed file. It reads the files on each
// call: the list is asked for rarely, and a cached state would lie right
// after the edit the user made to fix a broken file.
func listConfigFiles() []configFile {
	files := kaikiDirs().Files(theme.TemplateNames())
	checks := configFileChecks()
	out := make([]configFile, 0, len(files))
	for _, f := range files {
		out = append(out, describeConfigFile(f, checks[f.ID]))
	}
	return out
}

func configFilesReply() configFilesResult {
	opener := ""
	if argv, err := openerArgv(os.Getenv, "/", 0); err == nil {
		opener = openerName(argv)
	}
	return configFilesResult{Groups: layout.FileGroups(), Files: listConfigFiles(), OpensWith: opener}
}

// configFileChecks are the settings files a domain can validate beyond
// their syntax: a value kaiki does not know makes the file broken too, as it
// does for the command that reads it.
func configFileChecks() map[string]func() error {
	return map[string]func() error{
		"anim.json": func() error {
			_, err := buildAnimService().LoadConfig()
			return err
		},
		"overlay.json": func() error {
			_, err := buildOverlayManager().Config()
			return err
		},
		"ui.json": func() error { return buildThemeService().CheckUIStore() },
		"desktop.json": func() error {
			_, err := buildDesktopService().Settings()
			return err
		},
		"sounds.json": func() error {
			_, errConfig, _ := loadSoundFiles()
			return errConfig
		},
		"lang.json": func() error {
			_, err := loadLangOrder()
			return err
		},
		launcher.FileName: func() error { return newLauncherService(nil).CheckConfig() },
		"notifications.json": func() error {
			keys, err := readNotifySettings(notifySettingsPath())
			if err != nil {
				return err
			}
			_, err = notify.ParseSettings(keys)
			return err
		},
		feature.FileName: func() error {
			_, err := featureStore().Disabled()
			return err
		},
		"local.json": func() error {
			_, _, errLocal := loadSoundFiles()
			return errLocal
		},
	}
}

func describeConfigFile(f layout.File, check func() error) configFile {
	cf := configFile{File: f}
	raw, err := readListedFile(f)
	generated := f.Kind == layout.KindGenerated || (f.Marker != "" && bytes.Contains(raw, []byte(f.Marker)))
	if !generated {
		// What to change instead only applies to a file KaikiDE rewrites.
		cf.Instead, cf.EditInstead = "", ""
	}
	cf.State, cf.Error = listedFileState(f, err, generated, check)
	if f.Group == layout.GroupThemes {
		cf.ShadowsBuiltin = theme.IsBuiltin(strings.TrimSuffix(filepath.Base(f.Path), ".json"))
	}
	return cf
}

// listedFileState names the state from what reading the file gave.
func listedFileState(f layout.File, readErr error, generated bool, check func() error) (state, problem string) {
	missing := errors.Is(readErr, fs.ErrNotExist)
	if f.Kind == layout.KindTemplate {
		if missing {
			return fileBuiltin, ""
		}
		return fileOverridden, ""
	}
	switch {
	case missing:
		return fileMissing, ""
	case readErr != nil:
		return fileBroken, readErr.Error()
	case generated:
		return fileGenerated, ""
	}
	if err := checkListedFile(f, check); err != nil {
		return fileBroken, err.Error()
	}
	return fileYours, ""
}

// readListedFile reads the file only when its content decides its state (a
// marker); otherwise it asks whether the file is there.
func readListedFile(f layout.File) ([]byte, error) {
	if f.Marker != "" {
		return os.ReadFile(filepath.Clean(f.Path))
	}
	_, err := os.Stat(f.Path)
	return nil, err
}

// checkListedFile runs the syntax check `kaiki diag validate` uses, then the
// domain's own check when the file has one.
func checkListedFile(f layout.File, check func() error) error {
	if f.Format == layout.FormatJSON {
		if err := diag.CheckJSONFile(f.Path); err != nil {
			return err
		}
	}
	if check != nil {
		return check()
	}
	return nil
}

var (
	// errNotListedFile is an id that names no listed file. A path is such an
	// id: nothing but the list decides what may be opened.
	errNotListedFile = errors.New("not a file kaiki lists; see `kaiki config files`")
	// errNothingToOpen is a listed file that is not on disk.
	errNothingToOpen = errors.New("nothing to open")
)

// openableConfigFile finds the listed file with this id and refuses one
// that is not there: opening never creates a file.
func openableConfigFile(id string) (configFile, error) {
	for _, f := range listConfigFiles() {
		if f.ID != id {
			continue
		}
		switch f.State {
		case fileMissing:
			return f, fmt.Errorf("%w: %s does not exist, so the defaults apply; create %s to change them", errNothingToOpen, f.ID, f.Path)
		case fileBuiltin:
			name := strings.TrimPrefix(f.ID, "templates/")
			return f, fmt.Errorf("%w: %s is built in; `kaiki config edit --override %s` makes your own copy and opens it", errNothingToOpen, name, name)
		}
		return f, nil
	}
	return configFile{}, fmt.Errorf("%q: %w", id, errNotListedFile)
}
