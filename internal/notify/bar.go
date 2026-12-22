package notify

import "strconv"

// Bell glyphs (Nerd Font): idle, unread, Do Not Disturb.
const (
	glyphIdle   = "󰂚"
	glyphUnread = "󱅫"
	glyphDND    = "󰂛"
)

// Bar is the Waybar bell: the glyph with the unread count, alt for the
// module's format-icons and the classes style.css colours.
func (s *Store) Bar() BarStatus { return BarOf(s.State()) }

// BarOf computes the bell from a state the caller already has.
func BarOf(st State) BarStatus {
	n := st.Unread
	glyph := glyphIdle
	switch {
	case st.DND:
		glyph = glyphDND
	case n > 0:
		glyph = glyphUnread
	}
	b := BarStatus{Text: glyph, Alt: "none", Class: []string{}}
	if n > 0 {
		b.Text += " " + strconv.Itoa(n)
		b.Alt = "unread"
	}
	if st.DND {
		b.Alt = "dnd"
		b.Class = append(b.Class, "dnd")
	}
	if n > 0 {
		b.Class = append(b.Class, "unread")
	}
	if st.CriticalUnread {
		b.Class = append(b.Class, "critical")
	}
	b.Tooltip = "No new notifications"
	if n > 0 {
		b.Tooltip = strconv.Itoa(n) + " unread"
		if st.CriticalUnread {
			b.Tooltip += " · critical"
		}
	}
	if st.DND {
		b.Tooltip += " · Do Not Disturb"
	}
	b.Tooltip += "\nClick: open · Right click: Do Not Disturb"
	return b
}
