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
	"syscall"
	"time"

	"github.com/google/renameio/v2"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
	"github.com/LapisuZXC/KaikiDE/internal/platform/jsonkeep"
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
	// OpenID is the id `v1/config.open` takes for the ManagedBy file. The
	// caller fills it: the list of files that may be opened is not kept here.
	OpenID string `json:"open_id,omitempty"`
	// Backup is where the last change kept a hypridle.conf edited by hand.
	Backup string `json:"backup,omitempty"`
}

// Status is everything a settings surface needs: the values in effect, the
// defaults, what the user changed, and what each setting accepts.
type Status struct {
	Values     Settings `json:"values"`
	Defaults   Settings `json:"defaults"`
	Overridden []string `json:"overridden"`
	// Sources names the layer each field of Values comes from, by the names
	// of Fields. An idle time a file of the user's decides is left out: the
	// value held here is not the one in force.
	Sources  origin.Sources `json:"sources,omitempty"`
	Limits   Limits         `json:"limits"`
	Hypridle HypridleStatus `json:"hypridle"`
	// Styles lists what `style` takes.
	Styles []string `json:"styles"`
	File   string   `json:"file"`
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

// save replaces cur, which the file holds now, with next. Keys of the file that
// Patch does not have stay.
func (s *Service) save(cur, next Patch) error {
	was, err := os.ReadFile(filepath.Clean(s.file()))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read desktop settings: %w", err)
	}
	known, err := json.Marshal(cur)
	if err != nil {
		return fmt.Errorf("marshal desktop settings: %w", err)
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal desktop settings: %w", err)
	}
	if raw, err = jsonkeep.Merge(was, known, raw); err != nil {
		return err
	}
	return atomicfile.Write(s.file(), append(raw, '\n'), 0o600)
}

// Settings returns the values in effect. With a broken desktop.json they are
// the defaults, and the error says why: a volume key must still work.
func (s *Service) Settings() (Settings, error) {
	p, err := s.load()
	values, _ := s.inForce(p)
	return values, err
}

// inForce is the patch over the defaults, with the derived style when the
// patch names none, and the file that style follows from.
func (s *Service) inForce(p Patch) (values Settings, styleFile string) {
	base := Defaults()
	if p.Style == nil && s.deps.DerivedStyle != nil {
		if style, file := s.deps.DerivedStyle(); style != "" {
			base.Style, styleFile = style, file
		}
	}
	return p.over(base), styleFile
}

// ChosenStyle is the style desktop.json names, or "" when it names none or
// does not read.
func (s *Service) ChosenStyle() string {
	p, err := s.load()
	if err != nil || p.Style == nil {
		return ""
	}
	return *p.Style
}

// Status reports the settings and whose hypridle.conf is.
func (s *Service) Status() Status {
	p, err := s.load()
	st := s.statusOf(p)
	if err != nil {
		st.FileError = err.Error()
	}
	return st
}

func (s *Service) statusOf(p Patch) Status {
	values, styleFile := s.inForce(p)
	st := Status{
		Values:     values,
		Styles:     Styles(),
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
	st.Sources = p.sources(s.file(), st.Hypridle.ManagedBy != "")
	switch {
	case p.Style != nil:
		st.Sources[styleField] = origin.Source{Layer: origin.User, File: s.file()}
	case styleFile != "":
		st.Sources[styleField] = origin.Source{Layer: origin.User, File: styleFile}
	default:
		st.Sources[styleField] = origin.Source{Layer: origin.Default}
	}
	return st
}

// sources names the layer of each setting: the file for what it holds, the
// defaults for the rest.
func (p Patch) sources(file string, idleManaged bool) origin.Sources {
	out := origin.Sources{}
	for _, f := range fields() {
		switch {
		case f.idle && idleManaged:
		case *f.patch(&p) != nil:
			out[f.name] = origin.Source{Layer: origin.User, File: file}
		default:
			out[f.name] = origin.Source{Layer: origin.Default}
		}
	}
	return out
}

// Preview is what Set with the same arguments would leave behind, and the
// files it would write. It refuses what Set refuses and writes nothing.
func (s *Service) Preview(patch Patch, reset []string) (Status, []string, error) {
	if err := s.check(patch, reset); err != nil {
		return Status{}, nil, err
	}
	cur, err := s.load()
	if err != nil {
		return Status{}, nil, err
	}
	next := merge(cur, patch, reset)
	var writes []string
	if !samePatch(cur, next) {
		writes = append(writes, s.file())
	}
	if idle := next.over(Defaults()).Idle; idle != cur.over(Defaults()).Idle {
		if _, err := hypridle.Render(s.deps.ConfigDir, idle.timeouts()); err != nil {
			return Status{}, nil, err
		}
		writes = append(writes, s.hypridleFile())
	}
	return s.statusOf(next), writes, nil
}

// Set merges a patch into desktop.json and returns the fields in reset to
// their defaults. An idle change re-renders hypridle.conf and restarts
// hypridle; it is refused, with the rest of the request, while a file of the
// user's decides the timeouts.
func (s *Service) Set(ctx context.Context, patch Patch, reset []string) (Status, error) {
	if err := s.check(patch, reset); err != nil {
		return Status{}, err
	}
	backup, wroteHypridle, err := s.apply(patch, reset)
	if err != nil {
		return Status{}, err
	}
	if wroteHypridle {
		s.restartHypridle(ctx)
	}
	st := s.Status()
	st.Hypridle.Backup = backup
	return st, nil
}

// apply is the read-change-write of desktop.json and hypridle.conf, under
// the lock every writer takes. It returns the backup of a hand-edited
// hypridle.conf, if it made one, and whether hypridle.conf was written.
func (s *Service) apply(patch Patch, reset []string) (backup string, wroteHypridle bool, err error) {
	unlock, err := s.lock()
	if err != nil {
		return "", false, err
	}
	defer unlock()
	cur, err := s.load()
	if err != nil {
		return "", false, err
	}
	next := merge(cur, patch, reset)
	if samePatch(cur, next) {
		return "", false, nil
	}
	before, after := cur.over(Defaults()).Idle, next.over(Defaults()).Idle
	var conf []byte
	if before != after {
		// Rendered before anything is saved: a template that does not render
		// must not leave desktop.json ahead of hypridle.conf.
		if conf, err = hypridle.Render(s.deps.ConfigDir, after.timeouts()); err != nil {
			return "", false, err
		}
	}
	if err := s.save(cur, next); err != nil {
		return "", false, err
	}
	if conf == nil {
		return "", false, nil
	}
	backup, err = s.writeHypridle(before, conf)
	return backup, err == nil, err
}

// lock holds the one lock every writer of desktop.json takes: kaikid for the
// hub, and `kaiki desktop set` run without it. Each writes the whole file,
// so without the lock the slower of two writers puts back the file it read
// and the other's field is lost. The lock is on the directory, as for
// notifications.json, so no lock file is left beside the settings. An editor
// does not take it.
func (s *Service) lock() (func(), error) {
	dir := filepath.Dir(s.file())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create settings dir: %w", err)
	}
	f, err := os.Open(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", dir, err)
	}
	// Closing the directory drops the lock.
	return func() { _ = f.Close() }, nil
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

// writeHypridle writes the hypridle.conf rendered for the new idle times. It
// returns the backup it made, if any.
func (s *Service) writeHypridle(before Idle, conf []byte) (string, error) {
	path := s.hypridleFile()
	backup, err := s.keepHandEdits(path, before)
	if err != nil {
		return "", err
	}
	if err := atomicfile.Write(path, conf, 0o600); err != nil {
		return backup, fmt.Errorf("write %s: %w", path, err)
	}
	return backup, nil
}

// restartTimeout bounds systemctl: a user manager that does not answer must
// not keep the caller, and the hub's reply, waiting.
const restartTimeout = 5 * time.Second

// restartHypridle makes a running hypridle read the new file: it reads its
// config only at start. try-restart leaves a hypridle that is not running as
// the user unit alone; it reads the file at the next login.
func (s *Service) restartHypridle(ctx context.Context) {
	if !s.deps.Live || s.deps.Runner == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, restartTimeout)
	defer cancel()
	_, _, _ = s.deps.Runner.Run(ctx, "systemctl", "--user", "try-restart", "hypridle.service")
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
