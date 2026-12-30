package app

import (
	"context"
	"fmt"
	"io"
	"sync"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// sessionNotifier shows kaikid's own notices (reminders, the pomodoro
// timer, and system problems while the notifications are switched off).
// Nobody waits for their result, so it logs a failure itself: once per kind of
// failure, because a reminder is tried again every few seconds.
type sessionNotifier struct {
	client *dbus.Client
	log    io.Writer

	mu      sync.Mutex
	lastErr string
}

func (n *sessionNotifier) send(ctx context.Context, msg dbus.Notification) error {
	ctx, cancel := context.WithTimeout(ctx, dbusNotifyTimeout)
	defer cancel()
	_, err := n.client.Notify(ctx, msg)

	n.mu.Lock()
	defer n.mu.Unlock()
	if err == nil {
		n.lastErr = ""
		return nil
	}
	if text := err.Error(); text != n.lastErr {
		n.lastErr = text
		_, _ = fmt.Fprintf(n.log, "kaikid: could not show a notice: %v\n", err)
	}
	return err
}

// Notify makes it the calendar's Notifier.
func (n *sessionNotifier) Notify(ctx context.Context, summary, body, urgency string) error {
	return n.send(ctx, dbus.Notification{
		AppName: "kaiki",
		Summary: summary,
		Body:    body,
		Icon:    "alarm-symbolic",
		Urgency: dbus.ParseUrgency(urgency),
	})
}
