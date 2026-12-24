package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// This file decides about the files a pack had before and still has. The receipt
// knows what the pack wrote, so a file that holds something else is the user's
// work and stays, whatever strategy the module has: a strategy says how a pack
// goes into what it finds the first time.

// ReplaceAllEdited in PackOptions.ReplaceEdited stands for every edited file.
const ReplaceAllEdited = "all"

// offeredFile is a version of the pack to be kept for the user to look at.
type offeredFile struct {
	receipt.Offer
	data []byte
	// there says the file is in its place already.
	there bool
}

func splitWithheld(ops []packOp) (write, withheld []packOp) {
	for _, op := range ops {
		if op.withheld {
			withheld = append(withheld, op)
		} else {
			write = append(write, op)
		}
	}
	return write, withheld
}

// settleEdits finds the files the user has changed since the pack wrote them.
// Theirs stay. When the pack's version is a new one too, it goes to the pack's
// own directory, never next to the file, where an app could load it.
func (s *Service) settleEdits(claim *packClaim, old receipt.Receipt, withheld []packOp, opts PackOptions, rep *PackReport) error {
	asked, err := s.askedToReplace(claim, opts.ReplaceEdited)
	if err != nil {
		return err
	}
	guard := s.packWriteGuard()
	for i := range claim.ops {
		op := &claim.ops[i]
		at := slices.IndexFunc(old.Files, func(f receipt.File) bool { return f.Path == op.dst })
		if at < 0 || !op.owned() {
			continue
		}
		if err := s.settleEdit(guard, claim, op, old.Files[at], asked, old.Offers, rep); err != nil {
			return err
		}
	}
	for _, op := range withheld {
		if err := s.offer(claim, op, old.Offers); err != nil {
			return err
		}
	}
	s.nameWithheld(claim, withheld, rep)
	claim.settleOffers(old.Offers, claim.leftOut(rep))
	return nil
}

func (s *Service) settleEdit(guard *writeguard.Guard, claim *packClaim, op *packOp, was receipt.File, asked func(packOp) bool, offers []receipt.Offer, rep *PackReport) error {
	now, err := readVersion(op.at())
	op.ours, op.seen = !s.editedByUser(guard, was), now
	if op.ours {
		return nil // what cannot be read fails when it is written
	}
	if err == nil && claim.noEdit(*op, was, sha256Hex(now.data)) {
		op.ours = true
		return nil
	}
	if asked(*op) {
		if err != nil {
			return fmt.Errorf("read your version of %s: %w", op.at(), err)
		}
		op.ours = true
		return s.saveReplaced(claim, *op, was, now, rep)
	}
	op.keep = true
	edited := EditedFile{Path: op.at()}
	edited.NewVersion, err = s.offerIfNew(claim, *op, was, offers)
	rep.Edited = append(rep.Edited, edited)
	return err
}

// noEdit reports content that is not what the receipt says and is still no work
// of the user's to keep.
func (c *packClaim) noEdit(op packOp, was receipt.File, sum string) bool {
	if sum == c.written[op.dst] {
		return true // they made the very same change
	}
	// A version without the file had put back what was there before the pack, and
	// was cut short. The copy of that is still there.
	return c.unfinished && was.Prior != nil && was.Prior.SHA256 == sum
}

// offerIfNew keeps the pack's version of an edited file when it is not the one
// the user started from. It returns the path unless they have been told of it.
func (s *Service) offerIfNew(claim *packClaim, op packOp, was receipt.File, offers []receipt.Offer) (string, error) {
	known := slices.ContainsFunc(offers, func(o receipt.Offer) bool { return o.Path == op.dst })
	if !known && was.SHA256 == claim.written[op.dst] && len(was.Earlier) == 0 {
		return "", nil
	}
	if err := s.offer(claim, op, offers); err != nil {
		return "", err
	}
	last := claim.offers[len(claim.offers)-1]
	if last.there && known && !claim.unfinished {
		return "", nil
	}
	return s.receipts().OfferPath(claim.rec.Name, last.Offer), nil
}

// saveReplaced keeps the user's version before the pack's replaces it as asked.
func (s *Service) saveReplaced(claim *packClaim, op packOp, was receipt.File, now fileVersion, rep *PackReport) error {
	rel := s.savedName(was)
	if rel == "" {
		rel = s.nameInPack(op.dst)
	}
	savedAs, there, err := s.receipts().Free(claim.rec.Name, rel, now.data, nil)
	if err != nil {
		return err
	}
	claim.saves = append(claim.saves, asideEdit{savedAs: savedAs, from: op.at(), data: now.data, there: there})
	rep.Saved = append(rep.Saved, SavedFile{Path: op.at(), SavedAs: savedAs})
	return nil
}

// askedToReplace reads --replace-edited. A path that is no file of the pack is a
// mistake to report: the user believes they have settled something.
func (s *Service) askedToReplace(claim *packClaim, names []string) (func(packOp) bool, error) {
	paths := make(map[string]bool, len(names))
	for _, name := range names {
		if name == ReplaceAllEdited {
			continue
		}
		path := filepath.Clean(name)
		if rest, inHome := strings.CutPrefix(name, "~/"); inHome {
			path = filepath.Join(s.deps.HomeDir, rest)
		}
		path = onPath(path) // the report names a file of a disabled pack as it stands
		if claim.written[path] == "" {
			return nil, fmt.Errorf("%w: --replace-edited=%s: the pack writes no such file; give the path as the report shows it, or %q", ErrInvalidPack, name, ReplaceAllEdited)
		}
		paths[path] = true
	}
	all := slices.Contains(names, ReplaceAllEdited)
	return func(op packOp) bool {
		return all || op.strategy == packStrategyReplace && op.module == PackModuleConfig || paths[op.dst]
	}, nil
}

// nameInPack is a name for a copy of the file at path among the pack's own.
func (s *Service) nameInPack(path string) string {
	for _, base := range []struct{ name, dir string }{{"config", s.deps.ConfigDir}, {"share", s.userShareDir()}, {"home", s.deps.HomeDir}} {
		if rel, err := filepath.Rel(base.dir, path); err == nil && filepath.IsLocal(rel) {
			return filepath.Join(base.name, rel)
		}
	}
	return filepath.Base(path)
}

func (s *Service) offer(claim *packClaim, op packOp, old []receipt.Offer) error {
	data, err := buildPackPayload(op)
	if err != nil {
		return err
	}
	as, there, err := s.receipts().Offer(claim.rec.Name, s.nameInPack(op.dst), data, old)
	if err != nil {
		return fmt.Errorf("keep the pack's version of %s: %w", op.dst, err)
	}
	claim.offers = append(claim.offers, offeredFile{Offer: receipt.Offer{Path: op.dst, Module: op.module, As: as, SHA256: sha256Hex(data)}, data: data, there: there})
	return nil
}

// nameWithheld says where the new version of a directory that was left alone is.
func (s *Service) nameWithheld(claim *packClaim, withheld []packOp, rep *PackReport) {
	for i := range rep.ConfigSkipped {
		skip := &rep.ConfigSkipped[i]
		if slices.ContainsFunc(withheld, func(op packOp) bool { return s.configUnit(op.dst) == skip.Path }) {
			skip.NewVersion = s.receipts().OfferPath(claim.rec.Name, receipt.Offer{As: s.nameInPack(skip.Path)})
		}
	}
}

// settleOffers replaces the earlier offers but those of files this run did not
// look at.
func (c *packClaim) settleOffers(old []receipt.Offer, leftOut func(module, path string) bool) {
	for _, o := range c.offers {
		c.rec.Offers = append(c.rec.Offers, o.Offer)
	}
	for _, o := range old {
		same := func(have receipt.Offer) bool { return have.As == o.As }
		switch {
		case slices.ContainsFunc(c.rec.Offers, same):
		case leftOut(o.Module, o.Path):
			c.rec.Offers = append(c.rec.Offers, o)
		default:
			c.stale = append(c.stale, o)
		}
	}
}

// editTargets are the copies settleEdits plans, for the snapshot.
func (s *Service) editTargets(claim *packClaim) []snapshotTarget {
	name := claim.rec.Name
	var targets []snapshotTarget
	for _, a := range claim.saves {
		if !a.there {
			targets = append(targets, snapshotTarget{path: a.savedAs, pack: name, restored: sha256Hex(a.data), savedFrom: a.from})
		}
	}
	for _, o := range claim.offers {
		if !o.there {
			targets = append(targets, snapshotTarget{path: s.receipts().OfferPath(name, o.Offer), pack: name, sha256: o.SHA256})
		}
	}
	for _, o := range claim.stale {
		if s.receipts().OfferUntouched(name, o) {
			targets = append(targets, snapshotTarget{path: s.receipts().OfferPath(name, o), pack: name})
		}
	}
	return targets
}

func (s *Service) writeOffers(claim *packClaim) error {
	for _, a := range claim.saves {
		if err := a.run(); err != nil {
			return err
		}
	}
	for _, o := range claim.offers {
		if o.there {
			continue
		}
		if err := writeAtomic(s.receipts().OfferPath(claim.rec.Name, o.Offer), o.data, 0o600); err != nil {
			return fmt.Errorf("keep the pack's version of %s: %w", o.Path, err)
		}
	}
	return nil
}

// dropOffers deletes offers nobody needs. One the user has worked in is theirs.
func (s *Service) dropOffers(name string, offers []receipt.Offer) error {
	for _, o := range offers {
		if !s.receipts().OfferUntouched(name, o) {
			continue
		}
		if err := os.Remove(s.receipts().OfferPath(name, o)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	s.receipts().TidyOffers(name)
	return nil
}

// dropAllOffers plans what a removal does about them.
func (s *Service) dropAllOffers(rem *removal, rep *RemoveReport) {
	for _, o := range rem.rec.Offers {
		path := s.receipts().OfferPath(rem.rec.Name, o)
		if s.receipts().OfferUntouched(rem.rec.Name, o) {
			rem.drop = append(rem.drop, path)
		} else if there, err := exists(path); err != nil || there {
			rep.Kept = append(rep.Kept, KeptFile{Path: path, Reason: "a version of the pack that you changed"})
		}
	}
}
