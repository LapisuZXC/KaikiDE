package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

const (
	// notifyRetryInterval is how often kaikid tries again to take the bus
	// name while another daemon (an older shell, SwayNC) holds it.
	notifyRetryInterval = 5 * time.Second
	// whoNotifiesTimeout bounds the question to another notification daemon: the
	// list of parts waits for the answer.
	whoNotifiesTimeout = time.Second
	// waybarNotifySignal is the bell module's "signal" in Waybar's config.
	waybarNotifySignal = 11
)

// notifyImageDir holds the PNGs written for senders' image data; it lives in
// the runtime dir, so it goes with the session. Without a runtime dir there
// is none, and image data is not kept.
func notifyImageDir() string {
	runtime := os.Getenv("XDG_RUNTIME_DIR")
	if runtime == "" {
		return ""
	}
	return filepath.Join(runtime, "kaiki", "notify")
}

// notifyBusRelay is the service's Bus port: it forwards to the D-Bus server
// while kaikid owns the name, and drops signals otherwise.
type notifyBusRelay struct {
	repair func() // the Repair button: kaikid sent it, so no program waits for it
	srv    atomic.Pointer[dbus.NotifyServer]
}

func (r *notifyBusRelay) Closed(id uint32, reason notify.CloseReason) {
	if s := r.srv.Load(); s != nil {
		s.Closed(id, uint32(reason))
	}
}

func (r *notifyBusRelay) ActionInvoked(id uint32, action string) {
	if action == repairAction {
		r.repair()
		return
	}
	if s := r.srv.Load(); s != nil {
		s.ActionInvoked(id, action)
	}
}

func (r *notifyBusRelay) Replied(id uint32, text string) {
	if s := r.srv.Load(); s != nil {
		s.Replied(id, text)
	}
}

// notifyBusHandler turns the D-Bus server's requests into service calls.
type notifyBusHandler struct {
	ctx context.Context // of the daemon: a D-Bus call brings none
	svc *notify.Service
}

func (h notifyBusHandler) Notify(req dbus.NotifyRequest) uint32 {
	_, op := trace.Start(h.ctx, "job", "notification")
	defer op.End(nil)
	return h.svc.Notify(incomingFromRequest(req))
}

func incomingFromRequest(req dbus.NotifyRequest) notify.Incoming {
	actions := make([]notify.Action, 0, len(req.Actions))
	for _, a := range req.Actions {
		actions = append(actions, notify.Action{ID: a.ID, Label: a.Label})
	}
	return notify.Incoming{
		ReplacesID:       req.ReplacesID,
		AppName:          req.AppName,
		DesktopEntry:     req.DesktopEntry,
		AppIcon:          req.AppIcon,
		Summary:          req.Summary,
		Body:             req.Body,
		Image:            req.ImagePath,
		Actions:          actions,
		Urgency:          notify.UrgencyFromByte(req.Urgency),
		ExpireMS:         req.ExpireMS,
		Transient:        req.Transient,
		Resident:         req.Resident,
		HasReply:         req.HasReply,
		ReplyPlaceholder: req.ReplyPlaceholder,
		SuppressSound:    req.SuppressSound,
		Sound:            req.Sound,
	}
}

func (h notifyBusHandler) CloseNotification(id uint32) bool {
	return h.svc.CloseBySender(id)
}

// runNotifyServer takes org.freedesktop.Notifications and holds it until
// kaikid stops or the part is switched off. While another daemon holds the name, or there is no session
// bus yet, it tries again every few seconds and says so once.
func (d *daemonRuntime) runNotifyServer(ctx context.Context) {
	var lastErr string
	for {
		srv, err := d.startNotifyServer(ctx)
		if err == nil {
			lastErr = ""
			d.notifyBus.srv.Store(srv)
			// The connection can go (the bus restarts): take the name again.
			select {
			case <-ctx.Done():
			case <-srv.Done():
				_, _ = fmt.Fprintln(d.stderr, "kaikid: notifications: lost the session bus; taking the name again")
			}
			d.notifyBus.srv.Store(nil)
			_ = srv.Close()
			if ctx.Err() != nil {
				return
			}
			continue
		}
		if msg := err.Error(); msg != lastErr {
			_, _ = fmt.Fprintf(d.stderr, "kaikid: notifications: %v; trying again every %s\n", err, notifyRetryInterval)
			lastErr = msg
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(notifyRetryInterval):
		}
	}
}

func (d *daemonRuntime) startNotifyServer(ctx context.Context) (*dbus.NotifyServer, error) {
	srv, err := dbus.ConnectNotifyServer(notifyBusHandler{ctx: ctx, svc: d.notifySvc}, notifyImageDir(), Version)
	if err != nil {
		return nil, err
	}
	if err := srv.Start(); err != nil {
		_ = srv.Close()
		if errors.Is(err, dbus.ErrNameTaken) {
			return nil, err
		}
		return nil, fmt.Errorf("export the notification server: %w", err)
	}
	return srv, nil
}

// closeNotifyHub leaves no hub open for the day the part comes back. The
// history needs nothing here: its writer runs with the part off too.
func (d *daemonRuntime) closeNotifyHub() error {
	d.notifySvc.SetHub(false)
	return nil
}

// whoNotifies names the program that shows notifications in kaikid's place.
func (d *daemonRuntime) whoNotifies() string {
	ctx, cancel := context.WithTimeout(context.Background(), whoNotifiesTimeout)
	defer cancel()
	name, err := d.notices.client.NotificationServer(ctx)
	switch {
	case err != nil:
		return ""
	case name == "":
		return "No program shows notifications now"
	default:
		return "Notifications are shown by " + printable(name) + " now"
	}
}

// refreshWaybarNotify makes Waybar rerun the bell when it changed. Only the
// daemon that owns the name does it, so a kaikid without the bus (a test, a
// second instance) never pokes the desktop's bar.
func (d *daemonRuntime) refreshWaybarNotify(st notify.State) {
	if d.notifyBus.srv.Load() == nil {
		return
	}
	bar := notify.BarOf(st)
	d.notifyBarMu.Lock()
	same := bar.Text == d.notifyLastBar.Text && bar.Alt == d.notifyLastBar.Alt && bar.Tooltip == d.notifyLastBar.Tooltip
	d.notifyLastBar = bar
	d.notifyBarMu.Unlock()
	if !same {
		signalWaybar(waybarNotifySignal)
	}
}
