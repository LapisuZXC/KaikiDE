package receipt

// PriorCopy is a saved file one pack needs from another whose record goes.
type PriorCopy struct {
	From, To string
	Prior    Prior
}

// Edit is what the user had made of a file by the time the pack Holder took it
// over; Prior is Holder's copy of it.
type Edit struct {
	Holder string
	File   File
	Prior  Prior
}

// Unlinked is what follows from taking a pack out of a line of owners.
type Unlinked struct {
	// Copies have to be made before those of the pack that goes are deleted.
	Copies []PriorCopy
	// Edits are no longer named by the line and have to be kept elsewhere.
	Edits []Edit
}

func (u *Unlinked) add(more Unlinked) {
	u.Copies, u.Edits = append(u.Copies, more.Copies...), append(u.Edits, more.Edits...)
}

// Unlink takes the pack called gone out of the line of packs that had the file
// f of the pack called holder. What gone had replaced is then what the next pack
// of the line replaced. If the user had edited the file in between, the edit
// stays what comes back, unless movesAside says that a removal moves an edited
// file like it: put back later, it would run with no pack installed.
func Unlink(holder string, f File, gone string, movesAside func(File) bool) (File, Unlinked) {
	link := f.TakenFrom
	if link == nil {
		return f, Unlinked{}
	}
	if link.Pack != gone {
		below, out := Unlink(link.Pack, link.File, gone, movesAside)
		next := *link
		next.File = below
		f.TakenFrom = &next
		return f, out
	}
	var out Unlinked
	aside := link.Edited && f.Prior != nil && movesAside(f)
	if aside {
		out.Edits = append(out.Edits, Edit{Holder: holder, File: f, Prior: *f.Prior})
	}
	if aside || !link.Edited {
		f.Prior = link.File.Prior
		if f.Prior != nil {
			out.Copies = append(out.Copies, PriorCopy{From: gone, To: holder, Prior: *f.Prior})
		}
	}
	f.TakenFrom = link.File.TakenFrom
	f, more := Unlink(holder, f, gone, movesAside)
	out.add(more)
	return f, out
}
