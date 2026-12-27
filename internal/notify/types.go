// Package notify holds KaikiDE's notification state: the history, transient
// notifications, replacement by id, Do Not Disturb, the hub's open state and
// the Waybar bell. kaikid owns org.freedesktop.Notifications (ADR-0010); this
// package knows nothing of D-Bus or the socket, so all of it is testable.
package notify

import (
	"errors"
	"time"
)

// HistoryLimit caps the history; the oldest notification falls off first.
const HistoryLimit = 200

// Errors returned by Store.
var (
	ErrNotFound     = errors.New("no such notification")
	ErrNoSuchAction = errors.New("the notification has no such action")
	ErrNoReply      = errors.New("the notification takes no inline reply")
)

// Urgency is a notification's urgency level, as the shell styles it.
type Urgency string

// The freedesktop urgency levels.
const (
	UrgencyLow      Urgency = "low"
	UrgencyNormal   Urgency = "normal"
	UrgencyCritical Urgency = "critical"
)

// UrgencyFromByte maps the specification's urgency hint (0, 1, 2); anything
// above 2 is treated as critical rather than dropped.
func UrgencyFromByte(b byte) Urgency {
	switch b {
	case 0:
		return UrgencyLow
	case 1:
		return UrgencyNormal
	default:
		return UrgencyCritical
	}
}

// CloseReason is why a notification closed, as NotificationClosed reports it.
type CloseReason uint32

// The freedesktop close reasons.
const (
	ReasonExpired   CloseReason = 1
	ReasonDismissed CloseReason = 2
	ReasonClosed    CloseReason = 3
	ReasonUndefined CloseReason = 4
)

// Action is one button a sender offers; "default" is the click on the body.
type Action struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// Incoming is one Notify call, independent of the transport.
type Incoming struct {
	// NoPopup keeps the notification in the hub only, unless it is critical.
	NoPopup          bool
	ReplacesID       uint32
	AppName          string
	DesktopEntry     string
	AppIcon          string
	Summary          string
	Body             string
	Image            string
	Actions          []Action
	Urgency          Urgency
	ExpireMS         int32
	Transient        bool
	Resident         bool
	HasReply         bool
	ReplyPlaceholder string
	// SuppressSound is the sender's suppress-sound hint: it makes its own
	// sound, or wants none.
	SuppressSound bool
	// Sound is the sender's own sound, a theme name or an absolute path. It
	// plays in place of the urgency's.
	Sound string
	// SoundEvent names the desktop event whose sound this notification
	// makes instead of its urgency's; kaikid's own notifications set it.
	SoundEvent string
}

// Notification is one notification as the shell draws it.
type Notification struct {
	ID      uint32 `json:"id"`
	App     string `json:"app"`
	AppName string `json:"app_name"`
	AppIcon string `json:"app_icon"`
	Summary string `json:"summary"`
	// Body is the body as the sender wrote it, markup and all: not for display.
	Body string `json:"body"`
	// BodyHTML is the body as rich text that is safe to show (see BodyHTML the
	// function). Empty means Body is plain text, to be shown as it is.
	BodyHTML         string    `json:"body_html,omitempty"`
	Image            string    `json:"image"`
	Urgency          Urgency   `json:"urgency"`
	ExpireMS         int32     `json:"expire_ms"`
	Actions          []Action  `json:"actions"`
	HasReply         bool      `json:"has_reply"`
	ReplyPlaceholder string    `json:"reply_placeholder"`
	Resident         bool      `json:"resident"`
	Transient        bool      `json:"transient"`
	Time             time.Time `json:"time"`
	Read             bool      `json:"read"`
	// Muted is set by the app's rule: shown in the hub, never stored.
	Muted bool `json:"muted"`
	// short is the cut form State.Fit uses; nil when it needs none.
	short *Notification
	// size is what the notification takes on the wire while it is unread, the
	// longer of its two forms; 0 when it was not measured.
	size int
}

func (n Notification) clone() Notification {
	n.Actions = append([]Action(nil), n.Actions...)
	return n
}

func (n Notification) action(id string) bool {
	for _, a := range n.Actions {
		if a.ID == id {
			return true
		}
	}
	return false
}

// Arrival is what a Notify call did.
type Arrival struct {
	Notification Notification
	// Replaced is true when the call replaced a notification with the same id.
	Replaced bool
	// Popup is false during Do Not Disturb (except critical) and while the hub
	// is open, which already shows everything.
	Popup bool
	// Ring is true when the notification may make a sound: the app is not
	// muted, and Do Not Disturb is off or the notification is critical.
	Ring bool
	// Sound is the app rule's sound, which replaces the event sound.
	Sound string
	// Expired is a transient notification that will not pop up: it was not
	// kept, and its sender is told at once.
	Expired bool
	// Evicted lists what fell off the full history (or the transients).
	Evicted []Notification
	// previous is the replaced version, whose image may now be unused.
	previous []Notification
}

// State is a snapshot of everything the shell draws.
type State struct {
	History        []Notification `json:"history"`
	DND            bool           `json:"dnd"`
	HubOpen        bool           `json:"hub_open"`
	Unread         int            `json:"unread"`
	CriticalUnread bool           `json:"critical_unread"`
	Rules          Rules          `json:"rules"`
	// Popups lists the transient notifications still waiting for their popup
	// to go, so the shell drops one the sender withdrew.
	Popups []uint32 `json:"popups"`
	// Seq grows with every change: the shell ignores a state older than the
	// one it has (a reply racing an event).
	Seq uint64 `json:"seq"`
}

// BarStatus is the Waybar bell module's JSON.
type BarStatus struct {
	Text    string   `json:"text"`
	Alt     string   `json:"alt"`
	Class   []string `json:"class"`
	Tooltip string   `json:"tooltip"`
}
