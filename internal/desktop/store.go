package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/google/renameio/v2"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
)

// Range is the inclusive range of a setting.
type Range struct {
	Min int `json:"min"`
	Max int `json:"max"`
}

// Limits holds the ranges. An idle time may also be 0, never.
type Limits struct {
	Idle      Range `json:"idle"`
	Step      Range `json:"step"`
	TimeoutMS Range `json:"timeout_ms"`
}

// HypridleStatus says whose hypridle.conf is.
type HypridleStatus struct {
	Path string `json:"path"`
	// ManagedBy is the file of the user's that decides the idle timeouts, or
	// "" when KaikiDE renders hypridle.conf from the settings.
	ManagedBy string `json:"managed_by,omitempty"`
	// Backup is where the last change kept a hypridle.conf edited by hand.
	Backup string `json:"backup,omitempty"`
}

// Status is everything a settings surface needs: the values in effect, the
// defaults, what the user changed, and what each setting accepts.
type Status struct {
	Values     Settings       `json:"values"`
	Defaults   Settings       `json:"defaults"`
	Overridden []string       `json:"overridden"`
	Limits     Limits         `json:"limits"`
	Hypridle   HypridleStatus `json:"hypridle"`
	File       string         `json:"file"`
	// FileError says why desktop.json is not in effect; Values are then the defaults.
	FileError string `json:"file_error,omitempty"`
}

// load reads desktop.json. A missing file is an empty patch.
func (s *Service) load() (Patch, error) {
	raw, err := os.ReadFile(filepath.Clean(s.file()))
	if errors.Is(err, fs.ErrNotExist) {
		return Patch{}, nil
	}
	if err != nil {
		return Patch{}, fmt.Errorf("read desktop settings: %w", err)
	}
	// Reading a broken file as empty would let the next save replace
	// everything in it, so it is an error and the file stays as it is.
	var p Patch
	if err := json.Unmarshal(raw, &p); err != nil {
		return Patch{}, fmt.Errorf("%w: parse %s: %w", ErrInvalidFile, s.file(), err)
	}
	if err := p.validate(); err != nil {
		return Patch{}, fmt.Errorf("%w: %s: %s", ErrInvalidFile, s.file(), strings.TrimPrefix(err.Error(), ErrInvalidValue.Error()+": "))
	}
	return p, nil
}

func (s *Service) save(p Patch) error {
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal desktop settings: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(s.file()), 0o700); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	return renameio.WriteFile(s.file(), append(raw, '\n'), 0o600)
}

// Settings returns the values in effect. With a broken desktop.json they are
// the defaults, and the error says why: a volume key must still work.
func (s *Service) Settings() (Settings, error) {
	p, err := s.load()
	return p.over(Defaults()), err
}

// Status reports the settings and whose hypridle.conf is.
func (s *Service) Status() Status {
	p, err := s.load()
	st := Status{
		Values:     p.over(Defaults()),
		Defaults:   Defaults(),
		Overridden: p.names(),
		Limits: Limits{
			Idle:      Range{Min: idleMin, Max: idleMax},
			Step:      Range{Min: stepMin, Max: stepMax},
			TimeoutMS: Range{Min: timeoutMSMin, Max: timeoutMSMax},
		},
		Hypridle: HypridleStatus{Path: s.hypridleFile(), ManagedBy: hypridle.UserManaged(s.deps.ConfigDir, s.hypridleFile())},
		File:     s.file(),
	}
	if err != nil {
		st.FileError = err.Error()
	}
	return st
}

// Set merges a patch into desktop.json and returns the fields in reset to
// their defaults. An idle change re-renders hypridle.conf and restarts
// hypridle; it is refused, with the rest of the request, while a file of the
// user's decides the timeouts.
func (s *Service) Set(ctx context.Context, patch Patch, reset []string) (Status, error) {
	if err := s.check(patch, reset); err != nil {
		return Status{}, err
	}
	cur, err := s.load()
	if err != nil {
		return Status{}, err
	}
	next := merge(cur, patch, reset)
	if samePatch(cur, next) {
		return s.Status(), nil
	}
	before, after := cur.over(Defaults()).Idle, next.over(Defaults()).Idle
	var conf []byte
	if before != after {
		// Rendered before anything is saved: a template that does not render
		// must not leave desktop.json ahead of hypridle.conf.
		if conf, err = hypridle.Render(s.deps.ConfigDir, after.timeouts()); err != nil {
			return Status{}, err
		}
	}
	if err := s.save(next); err != nil {
		return Status{}, err
	}
	backup := ""
	if conf != nil {
		if backup, err = s.writeHypridle(ctx, before, conf); err != nil {
			return Status{}, err
		}
	}
	st := s.Status()
	st.Hypridle.Backup = backup
	return st, nil
}

// check refuses a request any part of which cannot be applied, before
// anything is read or written, so its valid half never lands alone.
func (s *Service) check(patch Patch, reset []string) error {
	known := Fields()
	for _, name := range reset {
		if !slices.Contains(known, name) {
			return fmt.Errorf("%w: unknown setting %q (one of %s)", ErrInvalidValue, name, strings.Join(known, ", "))
		}
	}
	if err := patch.validate(); err != nil {
		return err
	}
	if touchesIdle(patch, reset) {
		if by := hypridle.UserManaged(s.deps.ConfigDir, s.hypridleFile()); by != "" {
			return fmt.Errorf("%w: %s", ErrUserManaged, by)
		}
	}
	return nil
}

// writeHypridle writes the hypridle.conf rendered for the new idle times and
// restarts hypridle, which reads its config only at start. It returns the
// backup it made, if any.
func (s *Service) writeHypridle(ctx context.Context, before Idle, conf []byte) (string, error) {
	path := s.hypridleFile()
	backup, err := s.keepHandEdits(path, before)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return backup, fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}
	if err := renameio.WriteFile(path, conf, 0o600); err != nil {
		return backup, fmt.Errorf("write %s: %w", path, err)
	}
	if s.deps.Live && s.deps.Runner != nil {
		// try-restart: a hypridle that is not running as the user unit is
		// left alone and reads the file at the next login.
		_, _, _ = s.deps.Runner.Run(ctx, "systemctl", "--user", "try-restart", "hypridle.service")
	}
	return backup, nil
}

// keepHandEdits copies the hypridle.conf at path aside when it is not what
// KaikiDE rendered for the settings before this change. Until desktop.json
// existed, editing the generated file was the only way to change a timeout,
// and such an edit must not vanish at the first change made here.
func (s *Service) keepHandEdits(path string, before Idle) (string, error) {
	existing, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", path, err)
	}
	// Compared without the header, whose wording and length changed between
	// releases: a file an earlier release generated and nobody edited is no
	// hand edit.
	if ours, renderErr := hypridle.Render(s.deps.ConfigDir, before.timeouts()); renderErr == nil && bytes.Equal(afterHeader(existing), afterHeader(ours)) {
		return "", nil
	}
	backup := nextBackupName(path)
	if err := renameio.WriteFile(backup, existing, 0o600); err != nil {
		return "", fmt.Errorf("keep %s: %w", backup, err)
	}
	return backup, nil
}

// afterHeader drops the comment lines a hypridle.conf starts with.
func afterHeader(b []byte) []byte {
	for bytes.HasPrefix(b, []byte("#")) {
		_, b, _ = bytes.Cut(b, []byte("\n"))
	}
	return b
}

// nextBackupName follows the names the theme write guard uses: the first
// copy, the user's original, is never overwritten.
func nextBackupName(path string) string {
	name := path + ".kaiki-backup"
	for i := 1; ; i++ {
		if _, err := os.Stat(name); errors.Is(err, fs.ErrNotExist) {
			return name
		}
		name = path + ".kaiki-backup." + strconv.Itoa(i)
	}
}
