package receipt

import (
	"bytes"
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
	case slices.ContainsFunc(r.Offers, Offer.invalid):
		problem = "an entry of offers is damaged"
	default:
		problem = r.checkPaths()
	}
	if problem != "" {
		return errors.New(problem) //nolint:err113 // wrapped in ErrUnreadable by Load
	}
	return nil
}

func (f File) invalid() bool {
	return isNotCleanAbs(f.Path) || !isSHA256(f.SHA256) || (f.Prior != nil && !isSHA256(f.Prior.SHA256)) ||
		(f.TakenFrom != nil && (!ValidName(f.TakenFrom.Pack) || f.TakenFrom.File.Path != f.Path || f.TakenFrom.File.invalid()))
}

func (r Receipt) checkPaths() string {
	switch {
	case slices.ContainsFunc(r.CreatedDirs, isNotCleanAbs):
		return "an entry of created_dirs is damaged"
	case slices.ContainsFunc(r.Lists, func(l List) bool { return isNotCleanAbs(l.Path) }):
		return "an entry of lists is damaged"
	}
	return ""
}

func (o Offer) invalid() bool {
	return !filepath.IsLocal(o.As) || isNotCleanAbs(o.Path) || !isSHA256(o.SHA256)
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
	raw, err := Encode(r)
	if err != nil {
		return err
	}
	if err := atomicfile.Write(s.Path(r.Name), raw, 0o600); err != nil {
		return fmt.Errorf("write pack receipt %s: %w", s.Path(r.Name), err)
	}
	return nil
}

// Encode is the receipt as Save writes it.
func Encode(r Receipt) ([]byte, error) {
	r.Format = Format
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal pack receipt: %w", err)
	}
	return append(raw, '\n'), nil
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

// ReadPrior returns the saved copy p of the named pack.
func (s Store) ReadPrior(name string, p Prior) ([]byte, error) {
	return os.ReadFile(filepath.Clean(s.PriorPath(name, p)))
}

// Delete removes the receipt itself, and with it the pack from List.
func (s Store) Delete(name string) error {
	if !ValidName(name) {
		return fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	if err := os.Remove(s.Path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove pack receipt: %w", err)
	}
	return nil
}

// Free picks where to keep data as rel among the files saved for the named
// pack. A copy saved before is never overwritten, nor one of planned, content by
// path that the caller is about to save; there tells that the very same content
// is there already.
func (s Store) Free(name, rel string, data []byte, planned map[string][]byte) (path string, there bool, err error) {
	if !ValidName(name) || !filepath.IsLocal(rel) {
		return "", false, fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	return free(filepath.Join(s.Dir, name, "saved", rel), data, planned, func(string, []byte) bool { return false })
}

// free finds the first of base, base.1, base.2 and so on that is not taken, that
// holds data already or that mayReplace gives up.
func free(base string, data []byte, planned map[string][]byte, mayReplace func(path string, have []byte) bool) (path string, there bool, err error) {
	path = base
	for n := 1; ; n++ {
		have, err := os.ReadFile(filepath.Clean(path))
		if soon, ok := planned[path]; ok {
			have, err = soon, nil
		}
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return path, false, nil
		case err != nil:
			return "", false, err
		case bytes.Equal(have, data):
			return path, true, nil
		case mayReplace(path, have):
			return path, false, nil
		}
		path = fmt.Sprintf("%s.%d", base, n)
	}
}

func (s Store) offerDir(name string) string { return filepath.Join(s.Dir, name, "new") }

// OfferPath is where the offer o of the named pack is.
func (s Store) OfferPath(name string, o Offer) string {
	return filepath.Join(s.offerDir(name), o.As)
}

// Offer picks where to keep the pack's version of a file, data, as rel among the
// new versions of the named pack. It may replace one of old, but not when the
// user has worked in it.
func (s Store) Offer(name, rel string, data []byte, old []Offer) (as string, there bool, err error) {
	if !ValidName(name) || !filepath.IsLocal(rel) {
		return "", false, fmt.Errorf("%w: %q", ErrInvalidName, name)
	}
	path, there, err := free(filepath.Join(s.offerDir(name), rel), data, nil, func(path string, have []byte) bool {
		return slices.ContainsFunc(old, func(o Offer) bool { return s.OfferPath(name, o) == path && o.holds(have) })
	})
	if err != nil {
		return "", false, err
	}
	as, err = filepath.Rel(s.offerDir(name), path)
	return as, there, err
}

func (o Offer) holds(data []byte) bool {
	sum := sha256.Sum256(data)
	return o.SHA256 == hex.EncodeToString(sum[:])
}

// OfferUntouched reports whether the offer is there as it was made.
func (s Store) OfferUntouched(name string, o Offer) bool {
	have, err := os.ReadFile(filepath.Clean(s.OfferPath(name, o)))
	return err == nil && o.holds(have)
}

// TidyOffers deletes the empty directories that offers leave behind.
func (s Store) TidyOffers(name string) { removeEmptyDirs(s.offerDir(name)) }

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
	s.TidyOffers(r.Name)
	// Both fail on a directory that still holds something, which is the point.
	_ = os.Remove(s.priorDir(r.Name))
	_ = os.Remove(filepath.Join(s.Dir, r.Name))
	return nil
}

// removeEmptyDirs deletes dir and what is below it as far as there is no file.
func removeEmptyDirs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			removeEmptyDirs(filepath.Join(dir, e.Name()))
		}
	}
	_ = os.Remove(dir) // fails on one that still holds something
}
