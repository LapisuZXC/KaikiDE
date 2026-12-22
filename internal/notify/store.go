package notify

import (
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"
)

// Store is the notification state. It is safe for concurrent use: the D-Bus
// server and the socket handlers call it from their own goroutines.
type Store struct {
	mu         sync.Mutex
	now        func() time.Time
	nextID     uint32
	history    []Notification // newest first
	transients map[uint32]Notification
	dnd        bool
	hubOpen    bool
	rules      Rules
}

// NewStore returns an empty store; now is injected so tests control time.
func NewStore(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{now: now, transients: map[uint32]Notification{}}
}

// appKey groups notifications by app: the desktop entry when the sender gives
// one, since app names vary ("Telegram" and "Telegram Desktop").
func appKey(in Incoming) string {
	for _, s := range []string{in.DesktopEntry, in.AppName} {
		if s != "" {
			return strings.ToLower(s)
		}
	}
	return "unknown"
}

func (s *Store) newID() uint32 {
	s.nextID++
	if s.nextID == 0 { // 0 means "no id" in the specification
		s.nextID = 1
	}
	return s.nextID
}

func (s *Store) indexOf(id uint32) int {
	for i := range s.history {
		if s.history[i].ID == id {
			return i
		}
	}
	return -1
}

// Notify adds a notification, or replaces the one with in.ReplacesID in
// place: a download's progress updates the same entry and pops up again.
func (s *Store) Notify(in Incoming) Arrival {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := Notification{
		App:              appKey(in),
		AppName:          firstNonEmpty(in.AppName, in.DesktopEntry, "unknown"),
		AppIcon:          in.AppIcon,
		Summary:          in.Summary,
		Body:             in.Body,
		Image:            in.Image,
		Urgency:          in.Urgency,
		ExpireMS:         in.ExpireMS,
		Actions:          append([]Action(nil), in.Actions...),
		HasReply:         in.HasReply,
		ReplyPlaceholder: in.ReplyPlaceholder,
		Resident:         in.Resident,
		Transient:        in.Transient,
		Time:             s.now(),
		Read:             s.hubOpen,
	}
	if n.Urgency == "" {
		n.Urgency = UrgencyNormal
	}
	arr := s.arrival(&n)

	if in.ReplacesID != 0 {
		if i := s.indexOf(in.ReplacesID); i >= 0 {
			n.ID = in.ReplacesID
			arr.previous = []Notification{s.history[i]}
			s.history[i] = n
			arr.Notification, arr.Replaced = n.clone(), true
			return arr
		}
		if _, ok := s.transients[in.ReplacesID]; ok {
			n.ID = in.ReplacesID
			arr.previous = []Notification{s.transients[n.ID]}
			s.transients[n.ID] = n
			arr.Notification, arr.Replaced = n.clone(), true
			return arr
		}
	}
	n.ID = s.newID()
	arr.Notification = n.clone()
	if n.Transient {
		s.transients[n.ID] = n
		return arr
	}
	s.history = append([]Notification{n}, s.history...)
	if len(s.history) > HistoryLimit {
		arr.Evicted = append(arr.Evicted, s.history[HistoryLimit:]...)
		s.history = s.history[:HistoryLimit]
	}
	return arr
}

// arrival applies Do Not Disturb, the open hub and the app's rule. A
// critical notification breaks through all of them.
func (s *Store) arrival(n *Notification) Arrival {
	rule, critical := s.ruleFor(n.App), n.Urgency == UrgencyCritical
	if critical {
		rule = DefaultRule()
		rule.Sound = s.ruleFor(n.App).Sound
	}
	if rule.Mute {
		n.Muted, n.Read = true, true
		return Arrival{}
	}
	arr := Arrival{Popup: rule.Popup && !s.hubOpen && (!s.dnd || critical)}
	if !s.dnd || critical {
		arr.Sound = rule.Sound
	}
	return arr
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// Get finds a notification in the history or among the transient ones.
func (s *Store) Get(id uint32) (Notification, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.indexOf(id); i >= 0 {
		return s.history[i].clone(), true
	}
	if t, ok := s.transients[id]; ok {
		return t.clone(), true
	}
	return Notification{}, false
}

// take removes a notification from wherever it is.
func (s *Store) take(id uint32) (Notification, bool) {
	if i := s.indexOf(id); i >= 0 {
		n := s.history[i]
		s.history = append(s.history[:i:i], s.history[i+1:]...)
		return n, true
	}
	if t, ok := s.transients[id]; ok {
		delete(s.transients, id)
		return t, true
	}
	return Notification{}, false
}

// Close is the sender withdrawing its notification (CloseNotification): it
// leaves everywhere.
func (s *Store) Close(id uint32) (Notification, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.take(id)
}

// Dismiss removes exactly these notifications for the user and returns the
// ones it found, so a clear that waits for its animation spares newcomers.
func (s *Store) Dismiss(ids ...uint32) []Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	var gone []Notification
	for _, id := range ids {
		if n, ok := s.take(id); ok {
			gone = append(gone, n)
		}
	}
	return gone
}

// DismissAll empties the history.
func (s *Store) DismissAll() []Notification {
	s.mu.Lock()
	defer s.mu.Unlock()
	gone := s.history
	s.history = nil
	return gone
}

// Release forgets a transient notification once its popup went; a kept one
// stays in the history.
func (s *Store) Release(id uint32) (Notification, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.transients[id]
	if ok {
		delete(s.transients, id)
	}
	return t, ok
}

// Invoke checks an action and reports whether the notification goes with
// it: invoking dismisses one that is not resident, as the specification says.
func (s *Store) Invoke(id uint32, action string) (Notification, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.lookup(id)
	if !ok {
		return Notification{}, false, fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	if !n.action(action) {
		return Notification{}, false, fmt.Errorf("%w: %q", ErrNoSuchAction, action)
	}
	if n.Resident {
		return n.clone(), false, nil
	}
	s.take(id)
	return n.clone(), true, nil
}

// Reply checks that the notification takes an inline reply and removes it.
func (s *Store) Reply(id uint32) (Notification, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.lookup(id)
	if !ok {
		return Notification{}, fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	if !n.HasReply {
		return Notification{}, fmt.Errorf("%w: %d", ErrNoReply, id)
	}
	s.take(id)
	return n.clone(), nil
}

func (s *Store) lookup(id uint32) (Notification, bool) {
	if i := s.indexOf(id); i >= 0 {
		return s.history[i], true
	}
	t, ok := s.transients[id]
	return t, ok
}

// SetDND turns Do Not Disturb on or off and reports whether it changed.
func (s *Store) SetDND(on bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed := s.dnd != on
	s.dnd = on
	return changed
}

// SetHub records whether the hub is open. Closing it marks everything read:
// the user has seen the board.
func (s *Store) SetHub(open bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hubOpen == open {
		return false
	}
	if !open {
		for i := range s.history {
			s.history[i].Read = true
		}
	}
	s.hubOpen = open
	return true
}

// showsImage reports whether any notification still shows this image.
func (s *Store) showsImage(path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, n := range s.history {
		if n.Image == path {
			return true
		}
	}
	for _, n := range s.transients {
		if n.Image == path {
			return true
		}
	}
	return false
}

// State returns a snapshot the caller may change freely.
func (s *Store) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := State{History: make([]Notification, 0, len(s.history)), DND: s.dnd, HubOpen: s.hubOpen, Rules: maps.Clone(s.rules)}
	if st.Rules == nil {
		st.Rules = Rules{}
	}
	for _, n := range s.history {
		st.History = append(st.History, n.clone())
		if !n.Read {
			st.Unread++
			if n.Urgency == UrgencyCritical {
				st.CriticalUnread = true
			}
		}
	}
	return st
}
