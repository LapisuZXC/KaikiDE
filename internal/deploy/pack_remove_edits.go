package deploy

import (
	"fmt"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// asideEdit is an edit of a pack's file that another pack holds as what it
// replaced. When the edited pack goes, the edit goes to its saved files.
type asideEdit struct {
	savedAs string
	// from is the holder's copy.
	from  string
	data  []byte
	there bool
}

func (a asideEdit) run() error {
	if a.there {
		return nil
	}
	if err := writeAtomic(a.savedAs, a.data, 0o600); err != nil {
		return fmt.Errorf("save your edited version as %s: %w", a.savedAs, err)
	}
	return nil
}

func (s *Service) movesAside(f receipt.File) bool { return s.savedName(f) != "" }

// planAside finds where the edits go. A copy that cannot be read could not have
// come back either; the note says which. steps may save edits of the same files.
func (s *Service) planAside(name string, edits []receipt.Edit, steps []removeStep) (asides []asideEdit, notes []string, err error) {
	planned := make(map[string][]byte)
	for _, st := range steps {
		if st.savedAs != "" {
			planned[st.savedAs] = st.now.data
		}
	}
	for _, e := range edits {
		from := s.receipts().PriorPath(e.Holder, e.Prior)
		data, readErr := s.receipts().ReadPrior(e.Holder, e.Prior)
		if readErr != nil {
			notes = append(notes, fmt.Sprintf("your edited version of %s cannot be read: %v", e.File.Path, readErr))
			continue
		}
		path, there, err := s.receipts().Free(name, s.savedName(e.File), data, planned)
		if err != nil {
			return nil, nil, err
		}
		planned[path] = data
		asides = append(asides, asideEdit{savedAs: path, from: from, data: data, there: there})
	}
	return asides, notes, nil
}

// moveEditsAside plans what becomes of the edits the other packs held. after are
// their records without the pack that goes.
func (s *Service) moveEditsAside(rem *removal, after []receipt.Receipt, rep *RemoveReport) error {
	var notes []string
	var err error
	if rem.asides, notes, err = s.planAside(rem.rec.Name, rem.edits, rem.steps); err != nil {
		return err
	}
	rep.Notes = append(rep.Notes, notes...)
	for _, a := range rem.asides {
		i := slices.IndexFunc(rem.edits, func(e receipt.Edit) bool { return s.receipts().PriorPath(e.Holder, e.Prior) == a.from })
		rep.Saved = append(rep.Saved, SavedFile{Path: rem.edits[i].File.Path, SavedAs: a.savedAs})
		if !slices.Contains(rem.drop, a.from) && !namesPrior(after, rem.edits[i].Holder, rem.edits[i].Prior) {
			rem.drop = append(rem.drop, a.from)
		}
	}
	return nil
}

// namesPrior reports whether any record still needs the copy p of the pack.
func namesPrior(all []receipt.Receipt, pack string, p receipt.Prior) bool {
	return slices.ContainsFunc(all, func(r receipt.Receipt) bool {
		return slices.ContainsFunc(r.Files, func(f receipt.File) bool {
			for holder := r.Name; ; holder, f = f.TakenFrom.Pack, f.TakenFrom.File {
				if holder == pack && f.Prior != nil && f.Prior.SHA256 == p.SHA256 {
					return true
				}
				if f.TakenFrom == nil {
					return false
				}
			}
		})
	})
}
