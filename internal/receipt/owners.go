package receipt

// PriorCopy is a saved file one pack needs from another whose record goes.
type PriorCopy struct {
	From, To string
	Prior    Prior
}

// Unlink takes the pack called gone out of the line of packs that had the file
// f of the pack called holder. What gone had replaced is then what the next pack
// of the line replaced, unless the user had made the file theirs in between. The
// copies returned have to be made for that before those of gone are deleted.
func Unlink(holder string, f File, gone string) (File, []PriorCopy) {
	link := f.TakenFrom
	if link == nil {
		return f, nil
	}
	var copies []PriorCopy
	if link.Pack == gone {
		if !link.Edited {
			f.Prior = link.File.Prior
			if f.Prior != nil {
				copies = append(copies, PriorCopy{From: gone, To: holder, Prior: *f.Prior})
			}
		}
		f.TakenFrom = link.File.TakenFrom
		rest, more := Unlink(holder, f, gone)
		return rest, append(copies, more...)
	}
	below, copies := Unlink(link.Pack, link.File, gone)
	next := *link
	next.File = below
	f.TakenFrom = &next
	return f, copies
}
