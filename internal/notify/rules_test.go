package notify_test

import (
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
)

// fakePlayer records the sounds the service plays: rule sounds, and the
// event sounds of notifications without one.
type fakePlayer struct {
	mu     sync.Mutex
	sounds []string
	events []string
	sender []string
}

func (p *fakePlayer) PlaySender(sound, event string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sender = append(p.sender, sound+" for "+event)
}

func (p *fakePlayer) gotSender() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.sender...)
}

func (p *fakePlayer) PlayEvent(event string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, event)
}

func (p *fakePlayer) gotEvents() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.events...)
}

func (p *fakePlayer) Play(sound string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sounds = append(p.sounds, sound)
}

func (p *fakePlayer) got() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.sounds...)
}

func rulesService(t *testing.T, rules notify.Rules) (*notify.Service, *fakePub, *fakePlayer) {
	t.Helper()
	pub, player := &fakePub{}, &fakePlayer{}
	svc := notify.NewService(newStore(t), notify.ServiceDeps{Publisher: pub, Player: player})
	svc.SetRules(rules)
	return svc, pub, player
}

// A muted app's notifications go to the hub already read, without a popup or
// a sound, and never to the history on disk.
func TestMutedAppIsQuietAndNotKept(t *testing.T) {
	t.Parallel()
	svc, pub, player := rulesService(t, notify.Rules{"telegram": {Mute: true, Popup: true, Sound: "bell"}})
	svc.Notify(msg("Telegram", "chat"))
	st := svc.State()
	if len(st.History) != 1 || !st.History[0].Muted || !st.History[0].Read || st.Unread != 0 {
		t.Errorf("muted state = %+v, want one read, muted notification", st)
	}
	if len(pub.popups) != 0 || len(player.got()) != 0 {
		t.Errorf("muted app popped up %v or played %v", pub.popups, player.got())
	}
	raw, err := notify.EncodeHistory(st.History, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if ns, _ := notify.DecodeHistory(raw, time.Now()); len(ns) != 0 {
		t.Errorf("muted notification stored on disk: %s", raw)
	}
}

// "No popup" still counts on the bell and plays the app's sound.
func TestNoPopupKeepsCountAndSound(t *testing.T) {
	t.Parallel()
	svc, pub, player := rulesService(t, notify.Rules{"firefox": {Popup: false, Sound: "complete"}})
	svc.Notify(msg("Firefox", "download"))
	if st := svc.State(); st.Unread != 1 {
		t.Errorf("unread = %d, want 1", st.Unread)
	}
	if len(pub.popups) != 0 {
		t.Errorf("popups = %v, want none", pub.popups)
	}
	if got := player.got(); !slices.Equal(got, []string{"complete"}) {
		t.Errorf("sounds = %v, want [complete]", got)
	}
}

// A critical notification breaks through every rule, as through DND.
func TestCriticalBreaksThroughRules(t *testing.T) {
	t.Parallel()
	svc, pub, _ := rulesService(t, notify.Rules{"upower": {Mute: true}})
	in := msg("upower", "battery 3%")
	in.Urgency = notify.UrgencyCritical
	svc.Notify(in)
	st := svc.State()
	if len(pub.popups) != 1 || st.History[0].Muted || st.Unread != 1 {
		t.Errorf("critical under a mute rule: popups %v, state %+v", pub.popups, st)
	}
}

// A sound plays once per notification, not on every progress update, and
// not during Do Not Disturb.
func TestSoundOnlyForNewNotificationsOutsideDND(t *testing.T) {
	t.Parallel()
	svc, _, player := rulesService(t, notify.Rules{"telegram": {Popup: true, Sound: "message"}})
	id := svc.Notify(msg("Telegram", "1%"))
	up := msg("Telegram", "50%")
	up.ReplacesID = id
	svc.Notify(up)
	if err := svc.SetDNDMode("on"); err != nil {
		t.Fatal(err)
	}
	svc.Notify(msg("Telegram", "quiet"))
	if got := player.got(); !slices.Equal(got, []string{"message"}) {
		t.Errorf("sounds = %v, want one", got)
	}
}

func TestRulesAreInTheStateAndMatchAppKeys(t *testing.T) {
	t.Parallel()
	svc, _, _ := rulesService(t, notify.Rules{"org.telegram.desktop": {Popup: false}})
	if st := svc.State(); st.Rules["org.telegram.desktop"].Popup {
		t.Errorf("state rules = %+v", st.Rules)
	}
	pub := &fakePub{}
	svc = notify.NewService(newStore(t), notify.ServiceDeps{Publisher: pub})
	svc.SetRules(notify.Rules{"org.telegram.desktop": {Popup: false}})
	in := msg("Telegram", "hi")
	in.DesktopEntry = "org.telegram.Desktop" // keys are lowercase
	svc.Notify(in)
	if len(pub.popups) != 0 {
		t.Errorf("rule for the desktop entry did not apply")
	}
}

// The file form: a map by app, "popup" defaulting to true, unknown sounds
// rejected so a typo does not fail silently.
func TestParseRules(t *testing.T) {
	t.Parallel()
	rules, err := notify.ParseRules(json.RawMessage(`{"Telegram": {"mute": true}, "firefox": {"popup": false, "sound": "complete"}, "mpv": {"sound": "/usr/share/sounds/x.oga"}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := notify.Rules{
		"telegram": {Mute: true, Popup: true},
		"firefox":  {Popup: false, Sound: "complete"},
		"mpv":      {Popup: true, Sound: "/usr/share/sounds/x.oga"},
	}
	for app, r := range want {
		if rules[app] != r {
			t.Errorf("rules[%q] = %+v, want %+v", app, rules[app], r)
		}
	}
	if rules, err := notify.ParseRules(nil); err != nil || len(rules) != 0 {
		t.Errorf("no rules = %v, %v", rules, err)
	}
	for _, bad := range []string{`[]`, `{"a": 1}`, `{"a": {"sound": "../x"}}`, `{"a": {"sound": "rel/x.oga"}}`, `{"": {}}`} {
		if _, err := notify.ParseRules(json.RawMessage(bad)); !errors.Is(err, notify.ErrBadRule) {
			t.Errorf("ParseRules(%s) = %v, want ErrBadRule", bad, err)
		}
	}
	// Written back, a default rule leaves "popup" out.
	out, err := json.Marshal(notify.Rules{"telegram": {Popup: true, Mute: true}})
	if err != nil || string(out) != `{"telegram":{"mute":true}}` {
		t.Errorf("marshal = %s, %v", out, err)
	}
}
