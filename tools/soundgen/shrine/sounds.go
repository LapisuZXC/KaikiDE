package shrine

import "github.com/LapisuZXC/KaikiDE/tools/soundgen/synth"

// ThemeID is the theme's directory name, and what sounds.json calls it.
const ThemeID = "kaiki-shrine"

// wet is the reverb send: a little shrine-yard room.
const wet = 0.17

// Class sets how loud a sound is: the more often an event fires, the
// quieter it plays.
type Class int

// The level classes, with the loudest 50 ms each is matched to.
const (
	Frequent Class = iota // -30 dBFS
	Ordinary              // -25 dBFS
	Alert                 // -21 dBFS
	Rare                  // -25 dBFS
)

// LoudnessDB is the class's target level.
func (c Class) LoudnessDB() float64 {
	switch c {
	case Frequent:
		return -30
	case Alert:
		return -21
	default:
		return -25
	}
}

// Sound is one event's sound.
type Sound struct {
	// Name is the file name: a freedesktop sound name, or kaiki-* where the
	// naming specification has none.
	Name string
	// Key is the event's id in the design demo. It seeds the sound's random
	// sequence, so it must not change.
	Key   string
	Class Class
	build func(b *synth.Bus)
}

// Render synthesises the sound and masters it to its class's level.
func (s Sound) Render() synth.Stereo {
	return s.raw().Master(s.Class.LoudnessDB())
}

// raw is the sound before level matching and trimming.
func (s Sound) raw() synth.Stereo {
	b := synth.NewBus(synth.Hash("shrine/" + s.Key))
	s.build(b)
	return b.Render(wet)
}

// Sounds lists the theme, one sound per event.
func Sounds() []Sound {
	return []Sound{
		{Name: "message", Key: "notify-low", Class: Ordinary, build: notifyLow},
		{Name: "message-new-instant", Key: "notify-normal", Class: Ordinary, build: notifyNormal},
		{Name: "dialog-warning", Key: "notify-critical", Class: Alert, build: notifyCritical},
		{Name: "kaiki-notification-dismiss", Key: "notify-dismiss", Class: Frequent, build: notifyDismiss},
		{Name: "dialog-error", Key: "error", Class: Alert, build: errorSound},
		{Name: "audio-volume-change", Key: "volume", Class: Frequent, build: volume},
		{Name: "kaiki-brightness-change", Key: "brightness", Class: Frequent, build: brightness},
		{Name: "device-added", Key: "device-added", Class: Ordinary, build: deviceAdded},
		{Name: "device-removed", Key: "device-removed", Class: Ordinary, build: deviceRemoved},
		{Name: "power-plug", Key: "power-plug", Class: Ordinary, build: powerPlug},
		{Name: "power-unplug", Key: "power-unplug", Class: Ordinary, build: powerUnplug},
		{Name: "battery-caution", Key: "battery-caution", Class: Alert, build: batteryCaution},
		{Name: "battery-low", Key: "battery-low", Class: Alert, build: batteryLow},
		{Name: "screen-capture", Key: "screenshot", Class: Ordinary, build: screenshot},
		{Name: "kaiki-theme-switch", Key: "theme-switch", Class: Rare, build: themeSwitch},
		{Name: "window-slide-in", Key: "hub-open", Class: Frequent, build: hubOpen},
		{Name: "window-slide-out", Key: "hub-close", Class: Frequent, build: hubClose},
		{Name: "alarm-clock-elapsed", Key: "pomodoro", Class: Rare, build: pomodoro},
		{Name: "desktop-login", Key: "login", Class: Rare, build: login},
		{Name: "desktop-logout", Key: "logout", Class: Rare, build: logout},
	}
}

// One glass furin note, as if a draught moved the chime once.
func notifyLow(b *synth.Bus) {
	b.Bell(0, g6, furin(), synth.Bell{G: 0.2, D: 0.32, Strike: 0.25})
}

// A suzu shaken once, then a small chime a fourth up.
func notifyNormal(b *synth.Bus) {
	suzu(b, 0, 0.16, 3, 0.045, 0)
	b.Bell(0.14, d6, furin(), synth.Bell{G: 0.14, D: 0.2, Strike: 0.2})
}

// Hyoshigi struck twice, then a low temple bell with a minor second on top
// that does not resolve.
func notifyCritical(b *synth.Bus) {
	clap(b, 0, 0.3)
	clap(b, 0.13, 0.36)
	b.Bell(0.25, d4, bonsho(), synth.Bell{G: 0.2, D: 0.36, Beat: 0.9, Strike: 0.35})
	b.Bell(0.25, eb5, rin(), synth.Bell{G: 0.07, D: 0.3})
}

// Paper catching fire: sparse embers under a hiss that rises and goes.
func notifyDismiss(b *synth.Bus) {
	grains(b, 0, grainCloud{n: 26, span: 0.2, f1: 2500, f2: 8000, q: 3, g: 0.3, d: 0.006, skew: 1.5, fade: 0.8})
	b.Noise(0, synth.Noise{Type: synth.Highpass, F: 1500, F2: 6000, G: 0.06, A: 0.05, D: 0.14})
}

// The picture tears: glitch steps, then two bells a semitone apart beating
// against each other.
func errorSound(b *synth.Bus) {
	glitch(b, 0, 7, 0.024, 180, 2400, 0.2)
	b.Bell(0.17, d5, rin(), synth.Bell{G: 0.16, D: 0.42, Strike: 0.3})
	b.Bell(0.17, eb5, rin(), synth.Bell{G: 0.13, D: 0.42})
	b.Osc(0.17, synth.Osc{F: 150, F2: 70, G: 0.14, D: 0.22})
}

// One mokugyo tok: dry and woody, so twenty in a row are bearable.
func volume(b *synth.Bus) {
	tok(b, 0, 640, 0.3)
}

// The same gesture in glass: a furin tick, cut short.
func brightness(b *synth.Bus) {
	b.Bell(0, 2640, furin(), synth.Bell{G: 0.18, D: 0.09, Strike: 0.3})
}

// A clapper crack, then two chimes rising a fourth: something has arrived.
func deviceAdded(b *synth.Bus) {
	clap(b, 0, 0.26)
	b.Bell(0.07, a5, furin(), synth.Bell{G: 0.15, D: 0.2, Strike: 0.2})
	b.Bell(0.17, d6, furin(), synth.Bell{G: 0.17, D: 0.3, Strike: 0.2})
}

// The same two chimes falling, closed by a soft wooden tok.
func deviceRemoved(b *synth.Bus) {
	b.Bell(0, d6, furin(), synth.Bell{G: 0.15, D: 0.14, Strike: 0.2})
	b.Bell(0.09, a5, furin(), synth.Bell{G: 0.15, D: 0.18, Strike: 0.2})
	tok(b, 0.2, 420, 0.2)
}

// Kiribi, the flint struck for luck: two sparks, then a bowl bell.
func powerPlug(b *synth.Bus) {
	grains(b, 0, grainCloud{n: 5, span: 0.02, f1: 4000, f2: 9000, q: 4, g: 0.35, d: 0.005})
	grains(b, 0.09, grainCloud{n: 6, span: 0.02, f1: 4000, f2: 9000, q: 4, g: 0.4, d: 0.005})
	b.Bell(0.11, g5, rin(), synth.Bell{G: 0.15, D: 0.24, Beat: 1.1, Strike: 0.2})
}

// A bowl bell damped by a hand, and a low thud as it is set down.
func powerUnplug(b *synth.Bus) {
	b.Bell(0, d5, rin(), synth.Bell{G: 0.17, D: 0.14, Strike: 0.3})
	b.Osc(0.13, synth.Osc{F: 120, F2: 62, G: 0.2, D: 0.1})
	b.Noise(0.13, synth.Noise{Type: synth.Lowpass, F: 700, G: 0.1, D: 0.03})
}

// Two ka-don beats and a bowl bell over the second: plain to hear on laptop
// speakers.
func batteryCaution(b *synth.Bus) {
	kaDon(b, 0, 0.34)
	kaDon(b, 0.28, 0.3)
	b.Bell(0.28, a5, rin(), synth.Bell{G: 0.17, D: 0.36, Beat: 0.8, Strike: 0.3})
}

// Three ka-don beats closing in, then two bowl bells a semitone apart:
// urgent, not loud for its own sake.
func batteryLow(b *synth.Bus) {
	kaDon(b, 0, 0.3)
	kaDon(b, 0.19, 0.34)
	kaDon(b, 0.33, 0.4)
	b.Bell(0.33, d5, rin(), synth.Bell{G: 0.2, D: 0.5, Beat: 1.2, Strike: 0.35})
	b.Bell(0.33, eb5, rin(), synth.Bell{G: 0.15, D: 0.5})
}

// A brush stroke and a hanko seal pressed onto the page: a rising swish,
// the stamp's wooden knock, a glint of glass.
func screenshot(b *synth.Bus) {
	b.Noise(0, synth.Noise{F: 1400, F2: 5200, Q: 1.4, G: 0.16, A: 0.03, D: 0.07})
	tok(b, 0.1, 880, 0.3)
	b.Osc(0.1, synth.Osc{F: 210, F2: 120, G: 0.16, D: 0.06})
	b.Bell(0.13, a6, furin(), synth.Bell{G: 0.07, D: 0.16, Strike: 0.15})
}

// Wind through the yard carrying a furin phrase, D E flat G A, as the
// colours change.
func themeSwitch(b *synth.Bus) {
	b.Noise(0, synth.Noise{F: 500, F2: 2600, Q: 1.1, G: 0.11, A: 0.3, D: 0.6, Sweep: 0.5})
	for i, f := range []float64{d6, eb6, g6, a6} {
		at := 0.2 + float64(i)*0.13 + b.Rand()*0.02
		b.Bell(at, f, furin(), synth.Bell{G: 0.11 + float64(i)*0.012, D: 0.6, Strike: 0.15})
	}
}

// A paper screen pulled aside: a breath of noise sweeping up, with one
// grain of suzu at the end.
func hubOpen(b *synth.Bus) {
	b.Noise(0, synth.Noise{F: 1400, F2: 5200, Q: 1.4, G: 0.2, A: 0.05, D: 0.09})
	b.Bell(0.1, 3100, suzuBell(), synth.Bell{G: 0.06, D: 0.07, Strike: 0.5})
}

// The screen pushed back: the same breath sweeping down into a soft wooden
// stop.
func hubClose(b *synth.Bus) {
	b.Noise(0, synth.Noise{F: 4800, F2: 1200, Q: 1.4, G: 0.19, A: 0.03, D: 0.07})
	tok(b, 0.08, 420, 0.11)
}

// A bowl bell struck three times and left to ring, the way a sitting ends.
func pomodoro(b *synth.Bus) {
	for i, at := range []float64{0, 0.55, 1.1} {
		decay := 0.9
		if i == 2 {
			decay = 1.5
		}
		b.Bell(at, d5, rin(), synth.Bell{G: 0.14 + float64(i)*0.03, D: decay, Beat: 0.8, Strike: 0.35})
	}
}

// Arriving at the shrine: wind, the suzu rope shaken, one bowl bell that
// rings out.
func login(b *synth.Bus) {
	b.Noise(0, synth.Noise{F: 420, F2: 1500, Q: 0.9, G: 0.07, A: 0.35, D: 0.9, Sweep: 0.6})
	suzu(b, 0.2, 0.1, 5, 0.06, 0.2)
	b.Bell(0.55, d5, rin(), synth.Bell{G: 0.18, D: 1.6, Beat: 0.7, Strike: 0.3})
	b.Bell(0.55, a5, rin(), synth.Bell{G: 0.05, D: 1.1})
}

// Leaving: one lower bowl bell, and the wind going down behind it.
func logout(b *synth.Bus) {
	b.Bell(0, g4, rin(), synth.Bell{G: 0.18, D: 1.3, Beat: 0.6, Strike: 0.3})
	b.Noise(0.1, synth.Noise{F: 1400, F2: 320, Q: 0.9, G: 0.06, A: 0.25, D: 0.8, Sweep: 0.9})
}
