package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/plugin"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// maxOwnedExamples is how many files a refusal names.
const maxOwnedExamples = 5

// packClaim is what one apply does to the receipts: the record of the pack
// itself, and those of the packs that give up a file to --take-over.
type packClaim struct {
	rec    receipt.Receipt
	losers []receipt.Receipt
	// written is the hash of what the apply writes to each file it owns.
	written map[string]string
	// fresh are the owned files the pack's receipt did not name before, whose
	// present content is still to be looked at.
	fresh []packOp
	taken map[string]bool
	// leftBy are this pack's files from before the pack they are taken from now
	// had them. That one's run may have been cut short before it wrote its own.
	leftBy map[string]receipt.File
	// snapshotID is the snapshot of this apply, once it is taken.
	snapshotID string
	// ops are all files of the apply, those of the package lists included.
	ops []packOp
	// oldLists says the receipt is from before package names were recorded, so
	// the snapshots have to tell which of them the pack brought.
	oldLists bool
	// copies are earlier versions this claim needs from other packs.
	copies []receipt.PriorCopy
	// edits of files this pack had before are held by the losers; movesAside
	// says which of them must not come back.
	edits      []receipt.Edit
	movesAside func(receipt.File) bool
	asides     []asideEdit
	// pluginsOn were off with the pack they are taken from, pluginsOff go off with
	// this one.
	pluginsOn, pluginsOff []string
	// unfinished says an earlier apply of the pack was cut short.
	unfinished bool
	// opened says the receipt has been written as pending.
	opened bool
	// offers are the pack's versions of files the user keeps, stale the earlier
	// ones no longer needed, and saves the user's versions that are replaced.
	offers []offeredFile
	stale  []receipt.Offer
	saves  []asideEdit
	// dropped is what becomes of the files only the earlier version had.
	dropped *removal
	// ran are the modules of this run, and stillOpen those of an unfinished one
	// that it leaves out.
	ran, stillOpen []string
	// brought are the package names this version brings.
	brought []receipt.List
	// clear are the files that were switched off with the pack they are taken from.
	clear []switchedOff
}

func (s *Service) stateDir() string {
	if s.deps.StateDir != "" {
		return s.deps.StateDir
	}
	return filepath.Join(s.deps.HomeDir, ".local", "state", "kaiki")
}

func (s *Service) receipts() receipt.Store {
	return receipt.Store{Dir: filepath.Join(s.stateDir(), "packs")}
}

// owned reports whether the pack owns the file op writes. It owns what it
// writes whole. The package lists hold the user's names and those of other
// packs, whatever the strategy of this one, so no pack owns them; nor the bar
// file of the plugins, which no op writes.
func (op packOp) owned() bool {
	return op.module != PackModulePackages
}

// identifyPack picks the name a pack is recorded under. The name in pack.json
// can be any text, and a receipt needs a plain file name; the folder a git
// clone sits in is a temporary one, so there the URL stands in for it.
func identifyPack(rep *PackReport, name, folder string, opts PackOptions) {
	if name = strings.TrimSpace(name); receipt.ValidName(name) {
		rep.PackID = name
		return
	}
	if opts.Source != "" && opts.Pack == "" {
		folder = repoBaseName(opts.Source)
	}
	rep.PackID = receipt.NameFrom(folder)
	rep.Notes = append(rep.Notes, fmt.Sprintf(`pack.json gives no name of lowercase letters, digits and '-', so this pack is recorded as %q, after its folder`, rep.PackID))
}

func repoBaseName(source string) string {
	base := path.Base(strings.TrimRight(strings.ReplaceAll(source, ":", "/"), "/"))
	return strings.TrimSuffix(base, ".git")
}

// withoutCredentials drops the user part of an http(s) URL, where people put
// access tokens: the source is kept on disk and printed by kaiki pack list.
func withoutCredentials(source string) string {
	u, err := url.Parse(source)
	if err != nil || u.User == nil {
		return source
	}
	if _, hasPassword := u.User.Password(); !hasPassword && u.Scheme != "https" && u.Scheme != "http" {
		return source // ssh://git@host needs its user
	}
	u.User = nil
	return u.String()
}

// planClaim works out who owns what after the apply. It only reads, so a dry
// run refuses what the apply would.
func (s *Service) planClaim(ops []packOp, opts PackOptions, rep *PackReport) (*packClaim, error) {
	old, known, err := s.receiptToApplyOver(rep.PackID)
	if err != nil {
		return nil, err
	}
	if known {
		s.keepSwitchedOff(ops, old, rep)
	}
	ops, withheld := splitWithheld(ops)
	claim := &packClaim{
		dropped:    &removal{},
		ops:        ops,
		movesAside: s.movesAside,
		unfinished: known && old.Status == receipt.StatusPending,
		written:    make(map[string]string, len(ops)),
		taken:      make(map[string]bool),
		leftBy:     make(map[string]receipt.File),
		rec: receipt.Receipt{
			Name:        rep.PackID,
			PackVersion: rep.PackVersion,
			Source:      withoutCredentials(rep.PackPath),
			Pack:        opts.Pack,
			Enabled:     !known || old.Enabled,
		},
	}
	if known && sourceOf(old) != sourceOf(claim.rec) {
		rep.Notes = append(rep.Notes, fmt.Sprintf("a pack recorded as %q was applied from %s before; this one counts as a new version of it, and what it does not have is removed", rep.PackID, sourceOf(old)))
	}
	for _, step := range []func() error{
		func() error { return claim.settleModules(old, opts, rep) },
		func() error { return claim.addFiles(ops, old) },
		func() error { return s.settleOwners(claim, opts.TakeOver, rep) },
		func() error { return s.settleEdits(claim, old, withheld, opts, rep) },
		func() error { return s.claimShared(claim, old, known, rep) },
		func() error { return s.planDropped(claim, old, opts, rep) },
		func() error { rep.BindConflicts = s.applyConflicts(claim); return nil },
	} {
		if err := step(); err != nil {
			return nil, err
		}
	}
	return claim, nil
}

func (c *packClaim) settleModules(old receipt.Receipt, opts PackOptions, rep *PackReport) (err error) {
	if c.ran, err = parsePackModules(opts.Modules, applyPackModules()); err != nil {
		return err
	}
	if c.stillOpen = without(old.Open, c.ran); len(c.stillOpen) > 0 {
		rep.Notes = append(rep.Notes, fmt.Sprintf("an earlier apply did not finish %s; the pack stays recorded as unfinished until you apply it without --only", strings.Join(c.stillOpen, ", ")))
	}
	return nil
}

// receiptToApplyOver refuses a pack whose files are half way somewhere else.
func (s *Service) receiptToApplyOver(name string) (receipt.Receipt, bool, error) {
	old, known, err := s.packRecord(name)
	switch {
	case err != nil:
		err = fmt.Errorf("%w; move that file away and apply the pack again to record it anew", err)
	case old.Removing != "":
		// Its receipt names files that are gone or another pack's again.
		err = removalPending(name, ", then apply the pack")
	default:
		err = switchPending(old)
	}
	return old, known, err
}

// claimShared records what the pack does where it is not alone: directories,
// package lists, and app configs with files of the user's.
func (s *Service) claimShared(claim *packClaim, old receipt.Receipt, known bool, rep *PackReport) (err error) {
	claim.rec.LostTo = slices.DeleteFunc(slices.Clone(old.LostTo), func(name string) bool {
		return slices.ContainsFunc(rep.TakenOver, func(t TakenPath) bool { return t.Pack == name })
	})
	claim.rec.CreatedDirs = claim.createdDirs(old)
	claim.rec.ConfigSkipped = skippedConfigDirs(old, rep)
	if err := claim.claimLists(old, known && !old.ListsRecorded, rep); err != nil {
		return err
	}
	if claim.rec.ConfigDirs, err = s.sharedConfigDirs(claim.ops, old); err != nil {
		return err
	}
	var notes []string
	claim.asides, notes, err = s.planAside(claim.rec.Name, claim.edits, nil)
	rep.Notes = append(rep.Notes, notes...)
	for _, a := range claim.asides {
		rep.Notes = append(rep.Notes, "an edited file of this pack that another pack had taken over is kept as "+a.savedAs)
	}
	return err
}

func sourceOf(r receipt.Receipt) string {
	if r.Pack != "" {
		return r.Pack + " in " + r.Source
	}
	return r.Source
}

// addFiles lists the files of this apply and those of earlier ones it does not
// write: a run with --only leaves them on disk, and they are still the pack's.
// So are those a new version dropped, until the apply is done.
func (c *packClaim) addFiles(ops []packOp, old receipt.Receipt) error {
	before := make(map[string]receipt.File, len(old.Files))
	for _, f := range old.Files {
		before[f.Path] = f
	}
	c.rec.Files = []receipt.File{}
	for _, op := range ops {
		if !op.owned() {
			continue
		}
		payload, err := buildPackPayload(op)
		if err != nil {
			return err
		}
		f, known := before[op.dst]
		if !known {
			c.fresh = append(c.fresh, op)
		}
		f.Earlier = earlierOf(f, sha256Hex(payload))
		// Prior stays the first one: by now the pack replaces its own file.
		f.Path, f.Module, f.SHA256, f.Off = op.dst, op.module, sha256Hex(payload), op.off || (f.Off && op.name != hyprUserDirOp)
		c.written[f.Path] = f.SHA256
		c.rec.Files = append(c.rec.Files, f)
	}
	for _, f := range old.Files {
		if _, now := c.written[f.Path]; !now {
			c.rec.Files = append(c.rec.Files, f)
		}
	}
	slices.SortFunc(c.rec.Files, func(a, b receipt.File) int { return strings.Compare(a.Path, b.Path) })
	return nil
}

// earlierOf lists what the pack may have in the file until it holds sum.
func earlierOf(f receipt.File, sum string) []string {
	if f.SHA256 == "" || f.SHA256 == sum {
		return f.Earlier
	}
	return without(union(f.Earlier, []string{f.SHA256}), []string{sum})
}

func (c *packClaim) createdDirs(old receipt.Receipt) []string {
	paths := make([]string, 0, len(c.written))
	for p := range c.written {
		paths = append(paths, p)
	}
	dirs := append(missingParentDirs(paths), old.CreatedDirs...)
	sortDeepestFirst(dirs)
	return slices.Compact(dirs)
}

// skippedConfigDirs keeps the earlier list when this run did not look at the
// config module at all.
func skippedConfigDirs(old receipt.Receipt, rep *PackReport) []string {
	if !slices.Contains(rep.Modules, PackModuleConfig) {
		return old.ConfigSkipped
	}
	var dirs []string
	for _, skip := range rep.ConfigSkipped {
		dirs = append(dirs, skip.Dir)
	}
	return dirs
}

// settleOwners finds the files other packs own. Without takeOver one is enough
// to refuse the whole apply.
func (s *Service) settleOwners(claim *packClaim, takeOver bool, rep *PackReport) error {
	others, broken, err := s.packRecords()
	if err != nil {
		return err
	}
	for _, b := range broken {
		rep.Notes = append(rep.Notes, fmt.Sprintf("cannot check whether pack %q owns a file of this pack: %v", b.Name, b.Err))
	}
	guard := s.packWriteGuard()
	for _, other := range others {
		if other.Name == claim.rec.Name {
			continue
		}
		if err := claim.awaitsRemoval(other); err != nil {
			return err
		}
		rep.TakenOver = append(rep.TakenOver, claim.takeFrom(guard, other)...)
	}
	if len(rep.TakenOver) > 0 && !takeOver {
		return ownedError(rep.TakenOver)
	}
	return s.settleSwitchedOff(claim, rep)
}

// awaitsRemoval refuses to write what a removal that was cut short still names:
// the file may be the pack's, the user's or an earlier owner's again, and only
// finishing the removal settles which.
func (c *packClaim) awaitsRemoval(r receipt.Receipt) error {
	if !slices.ContainsFunc(r.Files, func(f receipt.File) bool { return c.written[f.Path] != "" }) {
		return nil
	}
	if r.Removing == "" {
		return switchPending(r)
	}
	return removalPending(r.Name, ", then apply the pack")
}

func (c *packClaim) noteLeftBy(f receipt.File) {
	for link := f.TakenFrom; link != nil; link = link.File.TakenFrom {
		if link.Pack == c.rec.Name && link.File.SHA256 != f.SHA256 {
			c.leftBy[f.Path] = link.File
		}
	}
}

// takeFrom moves the files of other that this pack writes too to this pack.
func (c *packClaim) takeFrom(guard *writeguard.Guard, other receipt.Receipt) []TakenPath {
	var taken []TakenPath
	for _, f := range other.Files {
		if c.written[f.Path] != "" {
			c.taken[f.Path] = true
			// Had this pack owned the file before other did, that part of the
			// line is over: it starts anew with what stands there now.
			c.noteLeftBy(f)
			was, out := receipt.Unlink(other.Name, f, c.rec.Name, c.movesAside)
			c.copies, c.edits = append(c.copies, out.Copies...), append(c.edits, out.Edits...)
			if f.Standing() != f.Path {
				c.clear = append(c.clear, switchedOff{path: f.Standing(), was: f})
			}
			i := slices.IndexFunc(c.rec.Files, func(own receipt.File) bool { return own.Path == f.Path })
			c.rec.Files[i].TakenFrom = &receipt.Taken{Pack: other.Name, File: was, Edited: packFileChanged(guard, f)}
			taken = append(taken, TakenPath{Path: f.Path, Pack: other.Name})
		}
	}
	if len(taken) == 0 {
		return nil
	}
	other.Files = slices.DeleteFunc(other.Files, func(f receipt.File) bool { return c.taken[f.Path] })
	if !slices.Contains(other.LostTo, c.rec.Name) {
		other.LostTo = append(other.LostTo, c.rec.Name)
	}
	c.losers = append(c.losers, other)
	return taken
}

func ownedError(taken []TakenPath) error {
	shown := make([]string, 0, maxOwnedExamples+1)
	for _, t := range taken[:min(len(taken), maxOwnedExamples)] {
		shown = append(shown, fmt.Sprintf("%s (%s)", t.Path, t.Pack))
	}
	if more := len(taken) - maxOwnedExamples; more > 0 {
		shown = append(shown, fmt.Sprintf("and %d more", more))
	}
	return fmt.Errorf("%w: %s; nothing was written; --take-over moves them to this pack and keeps the present version", ErrPathOwned, strings.Join(shown, ", "))
}

// openClaim saves what the apply will replace and records the pack as pending,
// all before its first file. The packs that lose a file are saved first: cut
// short in between, a file has no owner for a moment, never two.
func (s *Service) openClaim(claim *packClaim, label string) error {
	// keepPriors reads the copies that the earlier owners are given here.
	if err := s.copyPriors(claim.copies); err != nil {
		return err
	}
	if err := s.keepPriors(claim, label); err != nil {
		return err
	}
	for _, a := range claim.asides {
		if err := a.run(); err != nil {
			return err
		}
	}
	for _, r := range claim.losers {
		if err := s.receipts().Save(r); err != nil {
			return err
		}
	}
	if err := s.writeOffers(claim); err != nil {
		return err
	}
	claim.rec.Files = s.noteOff(claim.rec.Files, claim.dropped.pluginsOff)
	claim.rec.Status, claim.rec.Open = receipt.StatusPending, union(claim.stillOpen, claim.ran)
	err := s.receipts().Save(claim.rec)
	claim.opened = err == nil
	return err
}

func (s *Service) closeClaim(claim *packClaim) error {
	if err := s.dropOffers(claim.rec.Name, claim.stale); err != nil {
		return err
	}
	done := claim.withoutDropped()
	if len(claim.stillOpen) > 0 {
		// This run left out a module that an earlier one was cut short in.
		done.Status, done.Open = receipt.StatusPending, claim.stillOpen
	}
	// One that went with the last dropped file may be the user's when it is back.
	done.CreatedDirs = slices.DeleteFunc(slices.Clone(done.CreatedDirs), func(dir string) bool {
		_, err := os.Lstat(dir)
		return errors.Is(err, fs.ErrNotExist)
	})
	return s.receipts().Save(done)
}

// InstalledPack is one line of kaiki pack list without a source.
type InstalledPack struct {
	Name        string `json:"name"`
	PackVersion string `json:"pack_version,omitempty"`
	Source      string `json:"source,omitempty"`
	// Pack is the folder of packs/ in Source, for a shared repository.
	Pack string `json:"pack,omitempty"`
	// Status is installed, pending (an apply that did not finish), removing (a
	// removal that did not), enabling or disabling (a switch that did not) or
	// unreadable, and Error then says why.
	Status  string `json:"status"`
	Enabled bool   `json:"enabled"`
	// Files is how many files the pack owns.
	Files int `json:"files"`
	// Plugins are the folders of plugins the pack installed.
	Plugins []string `json:"plugins,omitempty"`
	// LostTo are the packs that took files of this one over.
	LostTo []string `json:"lost_to,omitempty"`
	// Loaded are files of a disabled pack that are in use all the same, and
	// SwitchedOff Hyprland files of an enabled one that are not: somebody renamed
	// them, or a rollback failed halfway.
	Loaded      []string `json:"loaded,omitempty"`
	SwitchedOff []string `json:"switched_off,omitempty"`
	Error       string   `json:"error,omitempty"`
}

func receiptPlugins(r receipt.Receipt) []string {
	var names []string
	for _, f := range r.Files {
		if f.Module == PackModulePlugins && filepath.Base(f.Path) == plugin.ManifestName {
			names = append(names, filepath.Base(filepath.Dir(f.Path)))
		}
	}
	return names
}

// InstalledPacks lists the packs that have a receipt, sorted by name.
func (s *Service) InstalledPacks() ([]InstalledPack, error) {
	receipts, broken, err := s.packRecords()
	if err != nil {
		return nil, err
	}
	disabled, disabledErr := s.pluginStore().Disabled()
	packs := make([]InstalledPack, 0, len(receipts)+len(broken))
	for _, r := range receipts {
		var loaded, off []string
		if disabledErr == nil && r.Status == receipt.StatusInstalled && r.Removing == "" && r.Switching == "" {
			loaded, off = s.misplaced(r, disabled)
		}
		switch {
		case r.Removing != "":
			r.Status = "removing"
		case r.Switching != "":
			r.Status = strings.TrimSuffix(switchVerb(r.Enabled), "e") + "ing"
		}
		packs = append(packs, InstalledPack{
			Name: r.Name, PackVersion: r.PackVersion, Source: r.Source, Pack: r.Pack,
			Status: r.Status, Enabled: r.Enabled, Files: len(r.Files), Plugins: receiptPlugins(r), LostTo: r.LostTo,
			Loaded: loaded, SwitchedOff: off,
		})
	}
	for _, b := range broken {
		packs = append(packs, InstalledPack{Name: b.Name, Status: "unreadable", Error: b.Err.Error()})
	}
	slices.SortFunc(packs, func(a, b InstalledPack) int { return strings.Compare(a.Name, b.Name) })
	return packs, nil
}
