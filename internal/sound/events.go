// Package sound decides which sound a desktop event makes, and whether it
// makes one now: the per-event switches, the sound theme lookup, Do Not
// Disturb and the rate limits. Playing is left to a Player, so the package
// never makes a noise in tests.
package sound

// Event ids are freedesktop sound names, so any installed sound theme can
// supply them; events the naming specification lacks get a kaiki- prefix,
// which other themes simply do not have.
const (
	EventNotifyLow      = "message"
	EventNotify         = "message-new-instant"
	EventNotifyCritical = "dialog-warning"
	EventNotifyDismiss  = "kaiki-notification-dismiss"
	EventError          = "dialog-error"
	EventVolume         = "audio-volume-change"
	EventBrightness     = "kaiki-brightness-change"
	EventDeviceAdded    = "device-added"
	EventDeviceRemoved  = "device-removed"
	EventPowerPlug      = "power-plug"
	EventPowerUnplug    = "power-unplug"
	EventBatteryCaution = "battery-caution"
	EventBatteryLow     = "battery-low"
	EventScreenshot     = "screen-capture"
	EventThemeSwitch    = "kaiki-theme-switch"
	EventHubOpen        = "window-slide-in"
	EventHubClose       = "window-slide-out"
	EventPomodoro       = "alarm-clock-elapsed"
	EventLogin          = "desktop-login"
	EventLogout         = "desktop-logout"
)

// Event is one thing on the desktop that can make a sound.
type Event struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	// Default is whether the event sounds when the user has not chosen.
	// Off for events that fire many times an hour and already show on
	// screen.
	Default bool `json:"default"`
	// BreaksDND marks the two alarms that sound during Do Not Disturb, as
	// critical popups break through it.
	BreaksDND bool `json:"breaks_dnd"`
}

// Events lists every event, in the order the status shows them.
func Events() []Event {
	return []Event{
		{ID: EventNotifyLow, Label: "Notification, low"},
		{ID: EventNotify, Label: "Notification, normal", Default: true},
		{ID: EventNotifyCritical, Label: "Notification, critical", Default: true, BreaksDND: true},
		{ID: EventNotifyDismiss, Label: "Notification dismissed"},
		{ID: EventError, Label: "Error", Default: true},
		{ID: EventVolume, Label: "Volume step", Default: true},
		{ID: EventBrightness, Label: "Brightness step"},
		{ID: EventDeviceAdded, Label: "USB device plugged in", Default: true},
		{ID: EventDeviceRemoved, Label: "USB device removed", Default: true},
		{ID: EventPowerPlug, Label: "Charger connected", Default: true},
		{ID: EventPowerUnplug, Label: "Charger disconnected", Default: true},
		{ID: EventBatteryCaution, Label: "Battery low", Default: true},
		{ID: EventBatteryLow, Label: "Battery critical", Default: true, BreaksDND: true},
		{ID: EventScreenshot, Label: "Screenshot", Default: true},
		{ID: EventThemeSwitch, Label: "Theme switch", Default: true},
		{ID: EventHubOpen, Label: "Hub opens"},
		{ID: EventHubClose, Label: "Hub closes"},
		{ID: EventPomodoro, Label: "Pomodoro ends", Default: true},
		{ID: EventLogin, Label: "Login", Default: true},
		{ID: EventLogout, Label: "Logout"},
	}
}

// FindEvent returns the event with this id.
func FindEvent(id string) (Event, bool) {
	for _, e := range Events() {
		if e.ID == id {
			return e, true
		}
	}
	return Event{}, false
}
