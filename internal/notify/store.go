package notify

import (
	"fmt"
	"maps"
	"slices"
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
	seq        uint64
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

// Limits on what a sender may store in memory; the disk form is cut further.
const (
	maxAppBytes     = 256
	maxIconBytes    = 1024
	maxSummaryBytes = 1024
	maxBodyBytes    = 16 * 1024
	// transientLimit bounds transients waiting for a popup that may never go
	// (no shell running).
	transientLimit = 32
)

// clip cuts s to at most limit bytes on a rune boundary.
func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return cutText(s, len(s)-limit)
}

// Notify adds a notification, or replaces the one with in.ReplacesID in
// place: a download's progress updates the same entry and pops up again.
// The replacement follows its own transient hint.
func (s *Store) Notify(in Incoming) Arrival {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := Notification{
		App:              clip(appKey(in), maxAppBytes),
		AppName:          clip(firstNonEmpty(in.AppName, in.DesktopEntry, "unknown"), maxAppBytes),
		AppIcon:          clip(in.AppIcon, maxIconBytes),
		Summary:          clip(in.Summary, maxSummaryBytes),
		Body:             clip(in.Body, maxBodyBytes),
		Image:            boundPath(in.Image),
		Urgency:          in.Urgency,
		ExpireMS:         in.ExpireMS,
		Actions:          boundActions(in.Actions),
		HasReply:         in.HasReply,
		ReplyPlaceholder: clip(in.ReplyPlaceholder, maxSummaryBytes),
		Resident:         in.Resident,
		Transient:        in.Transient,
		Time:             s.now(),
		Read:             s.hubOpen,
	}
	n.BodyHTML = BodyHTML(n.Body)
	if n.Urgency == "" {
		n.Urgency = UrgencyNormal
	}
	arr := s.arrival(&n, in.NoPopup)

	at := 0 // where a kept notification goes: the front, or where it was
	if in.ReplacesID != 0 {
		if old, i, ok := s.takeAt(in.ReplacesID); ok {
			n.ID, at = in.ReplacesID, max(i, 0)
			arr.previous, arr.Replaced = []Notification{old}, true
		}
	}
	if n.ID == 0 {
		n.ID = s.newID()
	}
	arr.Notification = n.clone()
	if n.Transient {
		if !arr.Popup {
			arr.Expired = true
			return arr
		}
		s.transients[n.ID] = n
		arr.Evicted = s.capTransients()
		return arr
	}
	s.history = slices.Insert(s.history, at, n.measured())
	if len(s.history) > HistoryLimit {
		arr.Evicted = append(arr.Evicted, s.history[HistoryLimit:]...)
		s.history = s.history[:HistoryLimit]
	}
	return arr
}

// takeAt removes a notification and says where it was in the history (-1
// for a transient).
func (s *Store) takeAt(id uint32) (Notification, int, bool) {
	if i := s.indexOf(id); i >= 0 {
		n := s.history[i]
		s.history = slices.Delete(s.history, i, i+1)
		return n, i, true
	}
	if t, ok := s.transients[id]; ok {
		delete(s.transients, id)
		return t, -1, true
	}
	return Notification{}, 0, false
}

// capTransients drops the oldest transients over the limit.
func (s *Store) capTransients() []Notification {
	var gone []Notification
	for len(s.transients) > transientLimit {
		oldest := uint32(0)
		for id, t := range s.transients {
			if oldest == 0 || t.Time.Before(s.transients[oldest].Time) || (t.Time.Equal(s.transients[oldest].Time) && id < oldest) {
				oldest = id
			}
		}
		gone = append(gone, s.transients[oldest])
		delete(s.transients, oldest)
	}
	return gone
}

// bump marks a change for the state's sequence number.
func (s *Store) bump() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seq++
}

// arrival applies Do Not Disturb, the open hub, held popups and the app's rule. A
// critical notification breaks through all of them but keeps its sound.
func (s *Store) arrival(n *Notification, noPopup bool) Arrival {
	rule, critical := s.ruleFor(n.App), n.Urgency == UrgencyCritical
	if critical {
		rule = Rule{Popup: true, Sound: rule.Sound}
	}
	if rule.Mute {
		n.Muted, n.Read = true, true
		return Arrival{}
	}
	arr := Arrival{Popup: rule.Popup && !s.hubOpen && (critical || !s.dnd && !noPopup)}
	if !s.dnd || critical {
		arr.Ring, arr.Sound = true, rule.Sound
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
	n, _, ok := s.takeAt(id)
	return n, ok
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

// DND reports whether Do Not Disturb is on.
func (s *Store) DND() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dnd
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
	st.Seq = s.seq
	st.Popups = make([]uint32, 0, len(s.transients))
	for id := range s.transients {
		st.Popups = append(st.Popups, id)
	}
	slices.Sort(st.Popups)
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
