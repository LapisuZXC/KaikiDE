package notify_test

import (
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

// A notification without a rule sound makes the event sound of its urgency.
func TestUrgencyPicksTheEventSound(t *testing.T) {
	t.Parallel()
	svc, _, player := rulesService(t, nil)
	for app, u := range map[string]notify.Urgency{"a": notify.UrgencyLow, "b": notify.UrgencyNormal, "c": notify.UrgencyCritical} {
		in := msg(app, "x")
		in.Urgency = u
		svc.Notify(in)
	}
	got := player.gotEvents()
	slices.Sort(got)
	if want := []string{"dialog-warning", "message", "message-new-instant"}; !slices.Equal(got, want) {
		t.Errorf("event sounds = %v, want %v", got, want)
	}
	if len(player.got()) != 0 {
		t.Errorf("rule sounds = %v, want none", player.got())
	}
}

// One sound per notification: the sender's suppress-sound hint, then the
// app's rule, then the notification's own event, then its urgency.
func TestOneSoundPerNotification(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		rules      notify.Rules
		in         func(*notify.Incoming)
		wantSounds []string
		wantEvents []string
	}{
		{"urgency alone", nil, func(*notify.Incoming) {}, nil, []string{"message-new-instant"}},
		{"a rule's sound replaces the urgency's", notify.Rules{"app": {Popup: true, Sound: "bell"}}, func(*notify.Incoming) {}, []string{"bell"}, nil},
		{"suppress-sound silences the urgency's", nil, func(in *notify.Incoming) { in.SuppressSound = true }, nil, nil},
		{"suppress-sound silences a rule's too", notify.Rules{"app": {Popup: true, Sound: "bell"}}, func(in *notify.Incoming) { in.SuppressSound = true }, nil, nil},
		{"the notification's own event replaces the urgency's", nil, func(in *notify.Incoming) { in.SoundEvent = "dialog-error" }, nil, []string{"dialog-error"}},
		{"a rule's sound beats the notification's own event", notify.Rules{"app": {Popup: true, Sound: "bell"}}, func(in *notify.Incoming) { in.SoundEvent = "dialog-error" }, []string{"bell"}, nil},
		{"a muted app is silent", notify.Rules{"app": {Mute: true, Popup: true}}, func(*notify.Incoming) {}, nil, nil},
		// Silent means no sound at all, whatever the app brings.
		{"a silent rule keeps the popup quiet", notify.Rules{"app": {Popup: true, Sound: notify.SoundSilent}}, func(*notify.Incoming) {}, nil, nil},
		{"a silent rule beats the notification's own event", notify.Rules{"app": {Popup: true, Sound: notify.SoundSilent}}, func(in *notify.Incoming) { in.SoundEvent = "dialog-error" }, nil, nil},
		{"a silent rule still lets a critical one ring", notify.Rules{"app": {Popup: true, Sound: notify.SoundSilent}}, func(in *notify.Incoming) { in.Urgency = notify.UrgencyCritical }, nil, []string{"dialog-warning"}},
		{"popups off still ring", notify.Rules{"app": {Popup: false}}, func(*notify.Incoming) {}, nil, []string{"message-new-instant"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, _, player := rulesService(t, tt.rules)
			in := msg("app", "x")
			tt.in(&in)
			svc.Notify(in)
			if got := player.got(); !slices.Equal(got, tt.wantSounds) {
				t.Errorf("rule sounds = %v, want %v", got, tt.wantSounds)
			}
			if got := player.gotEvents(); !slices.Equal(got, tt.wantEvents) {
				t.Errorf("event sounds = %v, want %v", got, tt.wantEvents)
			}
		})
	}
}

// The sound an app brings (Telegram's tone) takes the place of the urgency's
// only: a rule, Mute and Do Not Disturb come first.
func TestTheSendersSound(t *testing.T) {
	t.Parallel()
	const tone = "/home/u/tone.wav"
	for _, tt := range []struct {
		name       string
		rules      notify.Rules
		in         func(*notify.Incoming)
		dnd        bool
		wantSender []string
		wantSounds []string
		wantEvents []string
	}{
		{"no rule", nil, nil, false, []string{tone + " for message-new-instant"}, nil, nil},
		{"a silent rule", notify.Rules{"app": {Popup: true, Sound: notify.SoundSilent}}, nil, false, nil, nil, nil},
		{"a rule's sound", notify.Rules{"app": {Popup: true, Sound: "bell"}}, nil, false, nil, []string{"bell"}, nil},
		{"a muted app", notify.Rules{"app": {Mute: true, Popup: true}}, nil, false, nil, nil, nil},
		{"suppress-sound", nil, func(in *notify.Incoming) { in.SuppressSound = true }, false, nil, nil, nil},
		{"Do Not Disturb", nil, nil, true, nil, nil, nil},
		{"kaikid's own event", nil, func(in *notify.Incoming) { in.SoundEvent = "dialog-error" }, false, nil, nil, []string{"dialog-error"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc, _, player := rulesService(t, tt.rules)
			if tt.dnd {
				if err := svc.SetDNDMode("on"); err != nil {
					t.Fatal(err)
				}
			}
			in := msg("app", "x")
			in.Sound = tone
			if tt.in != nil {
				tt.in(&in)
			}
			svc.Notify(in)
			if got := player.gotSender(); !slices.Equal(got, tt.wantSender) {
				t.Errorf("sender's sounds = %v, want %v", got, tt.wantSender)
			}
			if got := player.got(); !slices.Equal(got, tt.wantSounds) {
				t.Errorf("rule sounds = %v, want %v", got, tt.wantSounds)
			}
			if got := player.gotEvents(); !slices.Equal(got, tt.wantEvents) {
				t.Errorf("event sounds = %v, want %v", got, tt.wantEvents)
			}
		})
	}
}

// The event sound follows the rule sound's limits: not for a sender's
// update, once per burst of one app, and during Do Not Disturb only for a
// critical notification.
func TestEventSoundLimits(t *testing.T) {
	t.Parallel()
	svc, _, player := rulesService(t, nil)
	id := svc.Notify(msg("Telegram", "1%"))
	up := msg("Telegram", "50%")
	up.ReplacesID = id
	svc.Notify(up)
	svc.Notify(msg("Telegram", "again at once"))
	if err := svc.SetDNDMode("on"); err != nil {
		t.Fatal(err)
	}
	svc.Notify(msg("Firefox", "quiet"))
	alarm := msg("upower", "battery 3%")
	alarm.Urgency = notify.UrgencyCritical
	svc.Notify(alarm)
	if got, want := player.gotEvents(), []string{"message-new-instant", "dialog-warning"}; !slices.Equal(got, want) {
		t.Errorf("event sounds = %v, want %v", got, want)
	}
}
