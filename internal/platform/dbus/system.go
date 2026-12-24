package dbus

import (
	"context"
	"errors"
	"fmt"

	godbus "github.com/godbus/dbus/v5"
)

const (
	busGetNameOwner = "org.freedesktop.DBus.GetNameOwner"

	propsGetAll  = "org.freedesktop.DBus.Properties.GetAll"
	propsIface   = "org.freedesktop.DBus.Properties"
	propsChanged = "PropertiesChanged"

	upowerDest        = "org.freedesktop.UPower"
	upowerPath        = "/org/freedesktop/UPower"
	upowerIface       = "org.freedesktop.UPower"
	upowerDisplayPath = "/org/freedesktop/UPower/devices/DisplayDevice"
	upowerDeviceIface = "org.freedesktop.UPower.Device"

	logindDest  = "org.freedesktop.login1"
	logindPath  = "/org/freedesktop/login1"
	logindIface = "org.freedesktop.login1.Manager"
	logindSleep = "PrepareForSleep"

	signalBacklog = 32
)

// Sentinel errors of the system bus watcher.
var (
	ErrSystemUnavailable = errors.New("system bus unavailable")
	ErrNoUPower          = errors.New("UPower does not answer")
)

// BatteryState is UPower's Device.State.
type BatteryState uint32

// The battery states UPower reports.
const (
	BatteryUnknown          BatteryState = 0
	BatteryCharging         BatteryState = 1
	BatteryDischarging      BatteryState = 2
	BatteryEmpty            BatteryState = 3
	BatteryFull             BatteryState = 4
	BatteryPendingCharge    BatteryState = 5
	BatteryPendingDischarge BatteryState = 6
)

// BatteryWarning is UPower's Device.WarningLevel.
type BatteryWarning uint32

// The warning levels UPower reports.
const (
	BatteryWarningUnknown  BatteryWarning = 0
	BatteryWarningNone     BatteryWarning = 1
	BatteryWarningLow      BatteryWarning = 3
	BatteryWarningCritical BatteryWarning = 4
	BatteryWarningAction   BatteryWarning = 5
)

// Power is UPower's view of the machine: the charger, and the display
// device, which stands for all of the machine's batteries together.
type Power struct {
	OnBattery bool
	// BatteryPresent is false on a desktop.
	BatteryPresent bool
	Percentage     float64
	State          BatteryState
	Warning        BatteryWarning
}

// SystemConn is the system bus seam: calls, and signals by match rule.
type SystemConn interface {
	Conn
	// AddMatchSignal asks the bus for one signal of one sender's object, or
	// of that object of any sender when sender is empty.
	AddMatchSignal(sender, path, iface, member string) error
	// Signal registers the channel that receives the matched signals. It
	// is closed when the connection goes.
	Signal(ch chan<- *godbus.Signal)
}

// SystemEvents are the callbacks of System.Watch; a nil one is skipped.
// They run on the watching goroutine, one at a time.
type SystemEvents struct {
	// Power gets the reading at the start, then one per change.
	Power func(Power)
	// PowerUnavailable is called once when UPower does not answer at the
	// start. Power is then never called.
	PowerUnavailable func(error)
	// Sleep is called when the machine is about to sleep, Resume when it
	// has woken.
	Sleep  func()
	Resume func()
}

// System watches the system bus for UPower and logind.
type System struct {
	conn SystemConn
}

// ConnectSystem opens a connection to the system bus.
func ConnectSystem() (*System, error) {
	c, err := godbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSystemUnavailable, err)
	}
	return NewSystem(godbusConn{conn: c}), nil
}

// NewSystem wraps a SystemConn (used in production and unit tests).
func NewSystem(conn SystemConn) *System {
	return &System{conn: conn}
}

// Close closes the connection.
func (s *System) Close() error {
	return s.conn.Close()
}

// Watch reports the power supply, sleeps and resumes until ctx ends (nil) or the
// bus connection goes (ErrSystemUnavailable). A machine without UPower still
// gets its resumes.
func (s *System) Watch(ctx context.Context, ev SystemEvents) error {
	// Subscribed before the first reading, so no change falls between.
	signals := make(chan *godbus.Signal, signalBacklog)
	s.conn.Signal(signals)
	// The sender is part of each rule, so no other service's broadcast
	// matches. A signal addressed to this connection passes the rules,
	// which is why handle checks the sender again.
	for _, m := range [][4]string{
		{upowerDest, upowerPath, propsIface, propsChanged},
		{upowerDest, upowerDisplayPath, propsIface, propsChanged},
		{logindDest, logindPath, logindIface, logindSleep},
	} {
		if err := s.conn.AddMatchSignal(m[0], m[1], m[2], m[3]); err != nil {
			return fmt.Errorf("%w: watch %s: %w", ErrSystemUnavailable, m[0], err)
		}
	}
	w := powerWatch{ev: ev, conn: s.conn, owners: map[string]string{}}
	w.start(ctx)
	for {
		select {
		case <-ctx.Done():
			return nil
		case sig, ok := <-signals:
			if !ok {
				return fmt.Errorf("%w: the connection closed", ErrSystemUnavailable)
			}
			w.handle(ctx, sig)
		}
	}
}

// powerWatch keeps the last reading: a change carries only what changed.
type powerWatch struct {
	ev      SystemEvents
	conn    Conn
	power   Power
	tracked bool
	// owners is the unique name behind each watched service, as last seen.
	owners map[string]string
}

// start takes the first reading. UPower is started by the bus on demand,
// like for every other client of it; where it is not installed the call
// fails and power stays untracked.
func (w *powerWatch) start(ctx context.Context) {
	for _, obj := range [][2]string{{upowerPath, upowerIface}, {upowerDisplayPath, upowerDeviceIface}} {
		body, err := w.conn.CallWithContext(ctx, upowerDest, obj[0], propsGetAll, obj[1])
		if err == nil && len(body) == 0 {
			err = fmt.Errorf("%w: empty GetAll reply", ErrProtocol)
		}
		if err != nil {
			if w.ev.PowerUnavailable != nil {
				w.ev.PowerUnavailable(fmt.Errorf("%w: %w", ErrNoUPower, err))
			}
			return
		}
		props, _ := body[0].(map[string]godbus.Variant)
		w.power.apply(props)
	}
	w.tracked = true
	w.report()
}

func (w *powerWatch) report() {
	if w.ev.Power != nil {
		w.ev.Power(w.power)
	}
}

func (w *powerWatch) handle(ctx context.Context, sig *godbus.Signal) {
	switch sig.Name {
	case logindIface + "." + logindSleep:
		// true announces the sleep, false the wake-up.
		start, ok := first[bool](sig.Body)
		if !ok || !w.sentBy(ctx, sig, logindDest) {
			return
		}
		fn := w.ev.Resume
		if start {
			fn = w.ev.Sleep
		}
		if fn != nil {
			fn()
		}
	case propsIface + "." + propsChanged:
		if props, ok := upowerChange(sig); ok && w.tracked && w.sentBy(ctx, sig, upowerDest) {
			w.power.apply(props)
			w.report()
		}
	}
}

// sentBy reports whether the signal comes from the owner of the service's
// name. On the system bus any user's process may send a signal straight to
// this connection, and the bus delivers it whatever the match rules say. The
// owner is asked for again only when the sender is not the one known, which
// is also how a restarted service is followed.
func (w *powerWatch) sentBy(ctx context.Context, sig *godbus.Signal, service string) bool {
	if sig.Sender == "" {
		return false
	}
	if w.owners[service] == sig.Sender {
		return true
	}
	body, err := w.conn.CallWithContext(ctx, busDest, busPath, busGetNameOwner, service)
	if err != nil {
		return false
	}
	owner, _ := first[string](body)
	w.owners[service] = owner
	return owner == sig.Sender
}

// upowerChange returns the changed properties of a PropertiesChanged
// (sa{sv}as) for one of the two UPower interfaces read here.
func upowerChange(sig *godbus.Signal) (map[string]godbus.Variant, bool) {
	iface, ok := first[string](sig.Body)
	if !ok || len(sig.Body) < 2 {
		return nil, false
	}
	manager := sig.Path == upowerPath && iface == upowerIface
	display := sig.Path == upowerDisplayPath && iface == upowerDeviceIface
	if !manager && !display {
		return nil, false
	}
	props, ok := sig.Body[1].(map[string]godbus.Variant)
	return props, ok
}

func first[T any](body []any) (T, bool) {
	var zero T
	if len(body) == 0 {
		return zero, false
	}
	v, ok := body[0].(T)
	return v, ok
}

// apply merges properties into the reading. The manager's and the device's
// names do not overlap, so one function serves both; a property of the
// wrong type keeps its old value.
func (p *Power) apply(props map[string]godbus.Variant) {
	set(props, "OnBattery", &p.OnBattery)
	set(props, "IsPresent", &p.BatteryPresent)
	set(props, "Percentage", &p.Percentage)
	var u uint32
	if set(props, "State", &u) {
		p.State = BatteryState(u)
	}
	if set(props, "WarningLevel", &u) {
		p.Warning = BatteryWarning(u)
	}
}

func set[T any](props map[string]godbus.Variant, name string, dst *T) bool {
	v, ok := props[name]
	if !ok {
		return false
	}
	val, ok := v.Value().(T)
	if ok {
		*dst = val
	}
	return ok
}

func (g godbusConn) AddMatchSignal(sender, path, iface, member string) error {
	rule := []godbus.MatchOption{
		godbus.WithMatchObjectPath(godbus.ObjectPath(path)),
		godbus.WithMatchInterface(iface),
		godbus.WithMatchMember(member),
	}
	if sender != "" {
		rule = append(rule, godbus.WithMatchSender(sender))
	}
	return g.conn.AddMatchSignal(rule...)
}

func (g godbusConn) Signal(ch chan<- *godbus.Signal) {
	g.conn.Signal(ch)
}
