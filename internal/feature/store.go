package feature

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
)

// FileName is the file of the choices in ~/.config/kaiki.
const FileName = "features.json"

const disabledKey = "disabled"

var (
	// ErrUnknown reports a name that is not a part of this KaikiDE.
	ErrUnknown = errors.New("no such part")
	// ErrOff reports a call to a part that is switched off.
	ErrOff = errors.New("switched off")
	// ErrInvalidFile reports a features.json that cannot be read as choices.
	ErrInvalidFile = errors.New("invalid features file")
)

// Store keeps the parts that are switched off. Only what differs from "all
// on" is written, so an update never has to touch the file and a part that is
// new in a later version starts on.
type Store struct {
	Path string
}

// NewStore places the store in KaikiDE's config directory (~/.config/kaiki).
func NewStore(kaikiConfigDir string) Store {
	return Store{Path: filepath.Join(kaikiConfigDir, FileName)}
}

// Disabled lists the parts that are off, as the file has them: a name this
// version does not know is kept. No file means all parts are on; a file that
// does not parse is an error, since "all on" would start what the user
// switched off.
func (s Store) Disabled() ([]ID, error) {
	_, off, err := s.read()
	return off, err
}

// Set switches a part and reports whether that changed the file. Other names
// and keys in the file stay: a newer KaikiDE may have written them.
func (s Store) Set(id ID, on bool) (bool, error) {
	if _, ok := ByID(id); !ok {
		return false, fmt.Errorf("%w: %q", ErrUnknown, id)
	}
	unlock, err := s.lock()
	if err != nil {
		return false, err
	}
	defer unlock()

	file, off, err := s.read()
	if err != nil {
		return false, err
	}
	if slices.Contains(off, id) == !on {
		return false, nil
	}
	off = slices.DeleteFunc(off, func(d ID) bool { return d == id })
	if !on {
		off = append(off, id)
		slices.Sort(off)
	}
	raw, err := json.Marshal(off)
	if err != nil {
		return false, err
	}
	file[disabledKey] = raw
	out, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return false, err
	}
	return true, atomicfile.Write(s.Path, append(out, '\n'), 0o600)
}

func (s Store) read() (map[string]json.RawMessage, []ID, error) {
	file := map[string]json.RawMessage{}
	raw, err := os.ReadFile(filepath.Clean(s.Path))
	if errors.Is(err, fs.ErrNotExist) {
		return file, []ID{}, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", s.Path, err)
	}
	// "null" and "[]" are valid JSON that would otherwise read as "all on".
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, nil, fmt.Errorf(`%w: %s: want an object, {"disabled": [names]}`, ErrInvalidFile, s.Path)
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, nil, fmt.Errorf("%w: %s: %w", ErrInvalidFile, s.Path, err)
	}
	off := []ID{}
	if list, ok := file[disabledKey]; ok {
		if err := json.Unmarshal(list, &off); err != nil || off == nil {
			return nil, nil, fmt.Errorf(`%w: %s: "disabled" must be a list of names`, ErrInvalidFile, s.Path)
		}
	}
	return file, off, nil
}

// lock holds the config directory for a read-change-write, as the other
// settings files do: kaikid and a command may switch two parts at once.
// Closing the directory drops the lock, and no lock file is left behind.
func (s Store) lock() (func(), error) {
	dir := filepath.Dir(s.Path)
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
	return func() { _ = f.Close() }, nil
}
