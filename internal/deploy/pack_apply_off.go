package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// keepSwitchedOff has the new version of each file written where the present one
// is, so that applying it switches nothing on or off. What is new follows the
// pack.
func (s *Service) keepSwitchedOff(ops []packOp, old receipt.Receipt, rep *PackReport) {
	for i := range ops {
		if ops[i].name != hyprUserDirOp {
			continue
		}
		at := slices.IndexFunc(old.Files, func(f receipt.File) bool { return f.Path == ops[i].dst })
		if ops[i].off = !old.Enabled; at >= 0 {
			ops[i].off = old.Files[at].Off
		}
	}
	if disabled, err := s.pluginStore().Disabled(); err == nil {
		rep.Notes = append(rep.Notes, s.misplacedNotes(old, disabled)...)
	}
	if old.Enabled {
		return
	}
	rep.Disabled = true
	rep.Notes = append(rep.Notes, fmt.Sprintf("this pack is disabled and stays so; kaiki pack enable %s switches it on", rep.PackID))
}

// settleSwitchedOff works out what the apply does about code that is switched
// off: that of this pack stays off, and what is taken from a disabled pack by one
// that is on is switched on.
func (s *Service) settleSwitchedOff(claim *packClaim, rep *PackReport) error {
	if !claim.rec.Enabled && len(rep.TakenOver) > 0 {
		return fmt.Errorf("%w: %s cannot take files over from %s; run kaiki pack enable %s first", ErrPackDisabled, claim.rec.Name, rep.TakenOver[0].Pack, claim.rec.Name)
	}
	if err := claim.nothingInTheWay(); err != nil {
		return err
	}
	disabled, err := s.pluginStore().Disabled()
	if err != nil && slices.ContainsFunc(claim.rec.Files, func(f receipt.File) bool { return s.pluginOf(f) != "" }) {
		return err
	}
	claim.settlePlugins(s, disabled, rep)
	return nil
}

func (c *packClaim) settlePlugins(s *Service, disabled []string, rep *PackReport) {
	for i := range c.rec.Files {
		f := &c.rec.Files[i]
		if c.written[f.Path] != "" && (c.unfinished || c.isFresh(f.Path)) {
			c.settleFile(f, s.pluginOf(*f), disabled)
		}
	}
	for i := range rep.Plugins {
		name := rep.Plugins[i].Name
		rep.Plugins[i].Disabled = !slices.Contains(c.pluginsOn, name) && (slices.Contains(disabled, name) || slices.Contains(c.pluginsOff, name))
	}
}

// settleFile does it for one file the pack has not had to the end of an apply;
// plugin is the one it belongs to, if any.
func (c *packClaim) settleFile(f *receipt.File, plugin string, disabled []string) {
	link := f.TakenFrom
	if c.unfinished && link != nil && link.File.Standing() != f.Path {
		c.clear = append(c.clear, link.File.Standing())
	}
	switch {
	case plugin == "":
	case !c.rec.Enabled && !slices.Contains(disabled, plugin):
		f.Off = true
		c.pluginsOff = append(c.pluginsOff, plugin)
	case c.rec.Enabled && link != nil && link.File.Off:
		c.pluginsOn = append(c.pluginsOn, plugin)
	}
}

func (c *packClaim) isFresh(path string) bool {
	return slices.ContainsFunc(c.fresh, func(op packOp) bool { return op.dst == path })
}

// nothingInTheWay looks at the places the pack has not been at before. A file
// next to a switched off one is the user's, and no saved copy would have it.
func (c *packClaim) nothingInTheWay() error {
	for _, op := range c.fresh {
		if !op.off {
			continue
		}
		now, err := readVersion(op.at())
		if err != nil {
			return err
		}
		if now.exists && sha256Hex(now.data) != c.written[op.dst] {
			return inTheWay(op.at(), "a file of this disabled pack")
		}
		if there, err := exists(op.dst); (err != nil || there) && !c.taken[op.dst] {
			// The two would be one file to a later enable and to a rollback.
			return errors.Join(err, inTheWay(op.dst, "a file of this disabled pack"))
		}
	}
	return c.freePlaceOfTaken()
}

// freePlaceOfTaken looks at the places that were empty as the pack they are taken
// from is disabled.
func (c *packClaim) freePlaceOfTaken() error {
	for _, f := range c.rec.Files {
		if f.TakenFrom == nil || !c.taken[f.Path] || f.TakenFrom.File.Standing() == f.Path {
			continue
		}
		if there, err := exists(f.Path); err != nil || there {
			return errors.Join(err, inTheWay(f.Path, "a file of this pack"))
		}
	}
	return nil
}

// settlePlugins has a plugin that was off with this pack forgotten, and one that
// goes back to a disabled pack switched off with that one.
func (s *Service) settlePlugins(rem *removal, after []receipt.Receipt) error {
	if !rem.plugins {
		return nil
	}
	disabled, err := s.pluginStore().Disabled()
	if err != nil {
		return err
	}
	rem.pluginsOn = s.offPlugins(rem.rec)
	for _, r := range after {
		s.settlePluginsOf(rem, r, disabled)
	}
	return nil
}

func (s *Service) settlePluginsOf(rem *removal, r receipt.Receipt, disabled []string) {
	for i := range r.Files {
		f := &r.Files[i]
		name := s.pluginOf(*f)
		if name == "" || !rem.returns(f.Path, r.Name) {
			continue
		}
		users := slices.Contains(disabled, name) && !slices.Contains(rem.pluginsOn, name) && !rem.maybeStillOff(f.Path)
		if f.Off = !r.Enabled && !users; f.Off {
			rem.pluginsOn = without(rem.pluginsOn, []string{name})
			rem.pluginsOff = append(rem.pluginsOff, name)
		}
	}
}

// maybeStillOff reports a file taken from a pack it was off with by a run that was
// cut short: it may never have switched the plugin on, or have it off again.
func (rem *removal) maybeStillOff(path string) bool {
	return rem.rec.Status == receipt.StatusPending && slices.ContainsFunc(rem.rec.Files, func(f receipt.File) bool {
		return f.Path == path && f.TakenFrom != nil && f.TakenFrom.File.Off
	})
}

// noteOff has the record say which plugins the run switches off for the pack they
// go back to. A run that finishes this one could take that for the user's doing.
func (s *Service) noteOff(files []receipt.File, plugins []string) []receipt.File {
	files = slices.Clone(files)
	for i, f := range files {
		if name := s.pluginOf(f); name != "" && f.TakenFrom != nil && slices.Contains(plugins, name) {
			link := *f.TakenFrom
			link.File.Off = true
			files[i].TakenFrom = &link
		}
	}
	return files
}

// returns reports whether the file goes back to the pack it was taken from.
func (rem *removal) returns(path, pack string) bool {
	return slices.ContainsFunc(rem.rec.Files, func(f receipt.File) bool {
		return f.Path == path && f.TakenFrom != nil && f.TakenFrom.Pack == pack
	})
}

// replaces is the file whose place op takes: for one that was switched off with
// the pack it is taken from, that one.
func (c *packClaim) replaces(op packOp) string {
	i := slices.IndexFunc(c.rec.Files, func(f receipt.File) bool { return f.Path == op.dst })
	if link := c.rec.Files[i].TakenFrom; c.taken[op.dst] && link != nil {
		return link.File.Standing()
	}
	return op.at()
}

// clearTaken deletes the switched off files whose place the pack has taken, and
// shows the plugins that are on now.
func (s *Service) clearTaken(claim *packClaim, rep *PackReport) error {
	for _, path := range claim.clear {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if len(claim.dropped.rec.Files) > 0 {
		removeCreatedDirs(claim.dropped.rec.CreatedDirs)
	}
	if !claim.changesPlugins() {
		return nil
	}
	return s.syncPluginBar(false, rep)
}

// findLeftOff finds switched off files of this pack that another one took over
// in a run that was cut short before it cleared them. Once no record names this
// pack, nobody else would.
func (rem *removal) findLeftOff(before, after []receipt.Receipt) {
	inUse := make(map[string]bool)
	for _, r := range after {
		for _, f := range r.Files {
			inUse[f.Standing()] = true
		}
	}
	for _, r := range before {
		for _, f := range r.Files {
			for link := f.TakenFrom; link != nil; link = link.File.TakenFrom {
				if rem.leftOff(*link) && !inUse[link.File.Standing()] {
					rem.offFiles = append(rem.offFiles, link.File.Standing())
				}
			}
		}
	}
}

func (rem *removal) leftOff(link receipt.Taken) bool {
	if link.Pack != rem.rec.Name || !link.File.Off || (rem.goes != nil && !rem.goes(link.File)) {
		return false
	}
	now, err := readVersion(link.File.Standing())
	return err == nil && now.exists && link.File.Wrote(sha256Hex(now.data))
}
