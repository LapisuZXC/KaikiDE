package notify

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ErrBadMode is a mode other than on/off/toggle or open/close/toggle.
var ErrBadMode = errors.New("unknown mode")

// Bus tells senders what happened to their notifications: the freedesktop
// NotificationClosed, ActionInvoked and NotificationReplied signals.
type Bus interface {
	Closed(id uint32, reason CloseReason)
	ActionInvoked(id uint32, action string)
	Replied(id uint32, text string)
}

// Publisher tells the shell: the whole state after every change, and each
// notification that should pop up.
type Publisher interface {
	Changed(st State)
	Popup(n Notification)
}

// Player makes a notification's one sound.
type Player interface {
	// Play plays an app rule's sound or its preview: a theme name or an
	// absolute path.
	Play(sound string)
	// PlayEvent plays a desktop event's sound, if the user has that event
	// on.
	PlayEvent(event string)
	// PlaySender plays the sound a sender brought in place of an event's: only
	// if the user has the event on, and the event's own when there is no such
	// sound.
	PlaySender(sound, event string)
}

// The event sounds a notification makes by urgency: names from the
// freedesktop sound naming specification.
const (
	soundLow      = "message"
	soundNormal   = "message-new-instant"
	soundCritical = "dialog-warning"
)

// ServiceDeps are the service's ports; any may be left out.
type ServiceDeps struct {
	Bus       Bus
	Publisher Publisher
	Player    Player
	// ImageDir holds the PNGs written for senders' image data. An image there
	// is removed once no notification shows it; files elsewhere are the
	// sender's and are never touched.
	ImageDir string
	// HoldPopups, when set, reports whether popups wait now. It is asked for
	// each notification that is not critical, without the service's lock.
	HoldPopups func() bool
}

// Service runs the notification state for kaikid: it changes the store and
// tells senders and the shell. The D-Bus server and the socket handlers call
// it; it knows neither.
type Service struct {
	store      *Store
	bus        Bus
	pub        Publisher
	player     Player
	imageDir   string
	holdPopups func() bool

	// mu runs one change at a time, from the store through to the publish,
	// so states reach the shell in the order they happened.
	mu sync.Mutex
	// lastSound is when each app last rang: a burst rings once.
	lastSound map[string]time.Time
}

// soundGap is how soon one app may ring again.
const soundGap = 500 * time.Millisecond

// NewService wires the store to its ports.
func NewService(store *Store, deps ServiceDeps) *Service {
	return &Service{store: store, bus: deps.Bus, pub: deps.Publisher, player: deps.Player, imageDir: deps.ImageDir, holdPopups: deps.HoldPopups, lastSound: map[string]time.Time{}}
}

// Notify takes one Notify call and returns the notification's id.
func (s *Service) Notify(in Incoming) uint32 {
	in.NoPopup = in.NoPopup || in.Urgency != UrgencyCritical && s.holdPopups != nil && s.holdPopups()
	s.mu.Lock()
	defer s.mu.Unlock()
	arr := s.store.Notify(in)
	if arr.Expired {
		s.closed([]Notification{arr.Notification}, ReasonExpired)
	}
	s.closed(arr.Evicted, ReasonExpired)
	s.dropImages(arr.previous)
	s.changed()
	if arr.Popup && s.pub != nil {
		s.pub.Popup(arr.Notification)
	}
	// A replacement (a download's progress) does not ring again.
	if arr.Ring && !arr.Replaced && !in.SuppressSound {
		s.ring(arr, in)
	}
	return arr.Notification.ID
}

// ring makes the notification's one sound: the app rule's if it has one
// (none for a silent rule, bar a critical one), else the event the sender
// named, else the sound the sender brought, else the urgency's.
func (s *Service) ring(arr Arrival, in Incoming) {
	if s.player == nil {
		return
	}
	app := arr.Notification.App
	now := time.Now()
	if now.Sub(s.lastSound[app]) < soundGap {
		return
	}
	s.lastSound[app] = now
	switch {
	case arr.Sound == SoundSilent && arr.Notification.Urgency == UrgencyCritical:
		s.player.PlayEvent(soundCritical)
	case arr.Sound == SoundSilent:
	case arr.Sound != "":
		s.player.Play(arr.Sound)
	case in.SoundEvent != "":
		s.player.PlayEvent(in.SoundEvent)
	case in.Sound != "":
		s.player.PlaySender(in.Sound, urgencySound(arr.Notification.Urgency))
	default:
		s.player.PlayEvent(urgencySound(arr.Notification.Urgency))
	}
}

func urgencySound(u Urgency) string {
	switch u {
	case UrgencyLow:
		return soundLow
	case UrgencyCritical:
		return soundCritical
	default:
		return soundNormal
	}
}

// CloseBySender handles CloseNotification and reports whether the
// notification existed: the specification wants an error otherwise.
func (s *Service) CloseBySender(id uint32) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, ok := s.store.Close(id)
	if ok {
		s.closed([]Notification{n}, ReasonClosed)
		s.changed()
	}
	return ok
}

// Dismiss removes exactly these notifications for the user.
func (s *Service) Dismiss(ids ...uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gone := s.store.Dismiss(ids...); len(gone) > 0 {
		s.closed(gone, ReasonDismissed)
		s.changed()
	}
}

// DismissAll empties the history.
func (s *Service) DismissAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if gone := s.store.DismissAll(); len(gone) > 0 {
		s.closed(gone, ReasonDismissed)
		s.changed()
	}
}

// Release forgets a transient notification whose popup went: for its
// sender it expired.
func (s *Service) Release(id uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n, ok := s.store.Release(id); ok {
		s.closed([]Notification{n}, ReasonExpired)
		s.changed() // the state lists transients
	}
}

// Invoke runs a sender's action; the notification goes with it unless it is
// resident.
func (s *Service) Invoke(id uint32, action string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, removed, err := s.store.Invoke(id, action)
	if err != nil {
		return err
	}
	if s.bus != nil {
		s.bus.ActionInvoked(id, action)
	}
	if removed {
		s.closed([]Notification{n}, ReasonDismissed)
		s.changed()
	}
	return nil
}

// Reply sends an inline reply and removes the notification.
func (s *Service) Reply(id uint32, text string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.store.Reply(id)
	if err != nil {
		return err
	}
	if s.bus != nil {
		s.bus.Replied(id, text)
	}
	s.closed([]Notification{n}, ReasonDismissed)
	s.changed()
	return nil
}

// SetDNDMode turns Do Not Disturb "on", "off" or "toggle"s it.
func (s *Service) SetDNDMode(mode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	on, err := resolveMode(mode, "on", "off", s.store.State().DND)
	if err != nil {
		return err
	}
	if s.store.SetDND(on) {
		s.changed()
	}
	return nil
}

// SetHubMode records the hub as "open", "close"d or "toggle"d; the shell
// follows the state, so `kaiki notify toggle` works through kaikid.
func (s *Service) SetHubMode(mode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	open, err := resolveMode(mode, "open", "close", s.store.State().HubOpen)
	if err != nil {
		return err
	}
	if s.store.SetHub(open) {
		s.changed()
	}
	return nil
}

// SetHub records the hub as open or closed.
func (s *Service) SetHub(open bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store.SetHub(open) {
		s.changed()
	}
}

func resolveMode(mode, on, off string, cur bool) (bool, error) {
	switch mode {
	case on:
		return true, nil
	case off:
		return false, nil
	case "toggle":
		return !cur, nil
	default:
		return false, fmt.Errorf("%w: %q (want %s, %s or toggle)", ErrBadMode, mode, on, off)
	}
}

// SetRules replaces the per-app rules and tells the shell, whose Rules tab
// shows them.
func (s *Service) SetRules(rules Rules) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.store.SetRules(rules) {
		s.changed()
	}
}

// PlaySound plays a sound now: a rule's, or a preview from the Rules tab.
func (s *Service) PlaySound(sound string) {
	if s.player != nil && sound != "" {
		s.player.Play(sound)
	}
}

// DND reports whether Do Not Disturb is on.
func (s *Service) DND() bool { return s.store.DND() }

// State returns a snapshot.
func (s *Service) State() State { return s.store.State() }

// Bar returns the Waybar bell.
func (s *Service) Bar() BarStatus { return s.store.Bar() }

func (s *Service) changed() {
	s.store.bump()
	if s.pub != nil {
		s.pub.Changed(s.store.State())
	}
}

// closed tells each sender and drops images nothing shows any more.
func (s *Service) closed(gone []Notification, reason CloseReason) {
	for _, n := range gone {
		if s.bus != nil {
			s.bus.Closed(n.ID, reason)
		}
	}
	s.dropImages(gone)
}

func (s *Service) dropImages(gone []Notification) {
	if s.imageDir == "" {
		return
	}
	dir := filepath.Clean(s.imageDir) + string(filepath.Separator)
	for _, n := range gone {
		if n.Image == "" || !strings.HasPrefix(filepath.Clean(n.Image), dir) {
			continue
		}
		if s.store.showsImage(n.Image) {
			continue
		}
		_ = os.Remove(n.Image)
	}
}
