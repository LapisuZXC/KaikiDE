package notify_test

import (
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

// The bell must read exactly as it did when the shell computed it: style.css
// and the tooltip text depend on these values.
func TestBarStatus(t *testing.T) {
	t.Parallel()
	s := newStore(t)

	empty := s.Bar()
	if empty.Text != "󰂚" || empty.Alt != "none" || len(empty.Class) != 0 ||
		empty.Tooltip != "No new notifications\nClick: open · Right click: Do Not Disturb" {
		t.Errorf("empty bar = %+v", empty)
	}

	s.Notify(msg("A", "a"))
	crit := msg("A", "b")
	crit.Urgency = notify.UrgencyCritical
	s.Notify(crit)
	busy := s.Bar()
	if busy.Text != "󱅫 2" || busy.Alt != "unread" || !slices.Equal(busy.Class, []string{"unread", "critical"}) ||
		busy.Tooltip != "2 unread · critical\nClick: open · Right click: Do Not Disturb" {
		t.Errorf("busy bar = %+v", busy)
	}

	s.SetDND(true)
	dnd := s.Bar()
	if dnd.Text != "󰂛 2" || dnd.Alt != "dnd" || !slices.Equal(dnd.Class, []string{"dnd", "unread", "critical"}) ||
		dnd.Tooltip != "2 unread · critical · Do Not Disturb\nClick: open · Right click: Do Not Disturb" {
		t.Errorf("dnd bar = %+v", dnd)
	}
}
