package receipt

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/atomicfile"
)

const fileExt = ".json"

// Store keeps receipts as Dir/<name>.json and the replaced files of each pack
// in Dir/<name>/prior/.
type Store struct {
	Dir string
}

// Path is where the receipt of the named pack is kept.
func (s Store) Path(name string) string {
	return filepath.Join(s.Dir, name+fileExt)
}

// Load reads one receipt; found is false when the pack has none. A file that
// is there and cannot be read is ErrUnreadable, never "none".
func (s Store) Load(name string) (r Receipt, found bool, err error) {
	if !ValidName(name) {
		return Receipt{}, false, fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	path := s.Path(name)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Receipt{}, false, nil
	}
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("not a regular file") //nolint:err113 // wrapped in ErrUnreadable below
	}
	var raw []byte
	if err == nil {
		raw, err = os.ReadFile(filepath.Clean(path))
	}
	if err == nil {
		r, err = parse(raw, name)
	}
	if err != nil {
		return Receipt{}, false, fmt.Errorf("%w %s: %w", ErrUnreadable, path, err)
	}
	return r, true, nil
}

func parse(raw []byte, name string) (Receipt, error) {
	var r Receipt
	if err := json.Unmarshal(raw, &r); err != nil {
		return Receipt{}, err
	}
	return r, r.check(name)
}

// check refuses what a KaikiDE of this format never writes. Later runs restore
// and delete files by these paths, so a damaged one must not pass.
func (r Receipt) check(name string) error {
	problem := ""
	switch {
	case r.Format < 1 || r.Format > Format:
		problem = fmt.Sprintf("format %d is not one this kaiki reads (1 to %d)", r.Format, Format)
	case r.Name != name:
		problem = fmt.Sprintf("it names the pack %q", r.Name)
	case r.Status != StatusPending && r.Status != StatusInstalled:
		problem = fmt.Sprintf("unknown status %q", r.Status)
	case slices.ContainsFunc(r.Files, File.invalid):
		problem = "an entry of files is damaged"
	case slices.ContainsFunc(r.CreatedDirs, isNotCleanAbs):
		problem = "an entry of created_dirs is damaged"
	}
	if problem != "" {
		return errors.New(problem) //nolint:err113 // wrapped in ErrUnreadable by Load
	}
	return nil
}

func (f File) invalid() bool {
	return isNotCleanAbs(f.Path) || !isSHA256(f.SHA256) || (f.Prior != nil && !isSHA256(f.Prior.SHA256))
}

func isNotCleanAbs(path string) bool {
	return !filepath.IsAbs(path) || filepath.Clean(path) != path
}

func isSHA256(s string) bool {
	raw, err := hex.DecodeString(s)
	return err == nil && len(raw) == sha256.Size
}

// List reads every receipt, sorted by name, and apart from them the ones that
// cannot be read.
func (s Store) List() ([]Receipt, []Unreadable, error) {
	entries, err := os.ReadDir(filepath.Clean(s.Dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("list pack receipts: %w", err)
	}
	var receipts []Receipt
	var broken []Unreadable
	for _, e := range entries {
		// A name with a leading dot is a write that was cut short.
		name, isReceipt := strings.CutSuffix(e.Name(), fileExt)
		if !isReceipt || strings.HasPrefix(name, ".") {
			continue
		}
		r, found, err := s.Load(name)
		switch {
		case err != nil:
			broken = append(broken, Unreadable{Name: name, Err: err})
		case found:
			receipts = append(receipts, r)
		}
	}
	return receipts, broken, nil
}

// Save writes the receipt in one step. It never replaces one it cannot read:
// that file may hold the only record of what a pack installed.
func (s Store) Save(r Receipt) error {
	if _, _, err := s.Load(r.Name); err != nil {
		return err
	}
	r.Format = Format
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal pack receipt: %w", err)
	}
	if err := atomicfile.Write(s.Path(r.Name), append(raw, '\n'), 0o600); err != nil {
		return fmt.Errorf("write pack receipt %s: %w", s.Path(r.Name), err)
	}
	return nil
}

func (s Store) priorDir(name string) string {
	return filepath.Join(s.Dir, name, "prior")
}

// PriorPath is where the saved copy p of the named pack is.
func (s Store) PriorPath(name string, p Prior) string {
	return filepath.Join(s.priorDir(name), p.SHA256)
}

// KeepPrior saves a file the named pack is about to replace.
func (s Store) KeepPrior(name string, data []byte, mode os.FileMode) (Prior, error) {
	if !ValidName(name) {
		return Prior{}, fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	sum := sha256.Sum256(data)
	p := Prior{SHA256: hex.EncodeToString(sum[:]), Mode: mode.Perm()}
	if err := atomicfile.Write(s.PriorPath(name, p), data, 0o600); err != nil {
		return Prior{}, fmt.Errorf("keep the file pack %s replaces: %w", name, err)
	}
	return p, nil
}

// DropPriors deletes the copies r names, for a receipt that is gone, except
// those of the paths in keep.
func (s Store) DropPriors(r Receipt, keep []string) error {
	if !ValidName(r.Name) {
		return fmt.Errorf("%w: %q", ErrInvalidName, r.Name)
	}
	kept := make(map[string]bool)
	for _, f := range r.Files {
		if f.Prior != nil && slices.Contains(keep, f.Path) {
			kept[f.Prior.SHA256] = true
		}
	}
	for _, f := range r.Files {
		if f.Prior == nil || kept[f.Prior.SHA256] {
			continue
		}
		if err := os.Remove(s.PriorPath(r.Name, *f.Prior)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove a saved copy of pack %s: %w", r.Name, err)
		}
	}
	// Both fail on a directory that still holds something, which is the point.
	_ = os.Remove(s.priorDir(r.Name))
	_ = os.Remove(filepath.Join(s.Dir, r.Name))
	return nil
}
