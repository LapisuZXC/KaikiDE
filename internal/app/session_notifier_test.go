package app_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

type switchedBus struct{ err error }

func (b *switchedBus) CallWithContext(context.Context, string, string, string, ...any) ([]any, error) {
	return []any{uint32(1)}, b.err
}
func (*switchedBus) Close() error { return nil }

// A reminder that could not be shown must come back as an error, or the
// calendar counts it as shown; it is tried every few seconds, so the log gets
// one line for each outage.
func TestReminderFailureIsReturnedAndLoggedOnce(t *testing.T) {
	t.Parallel()
	bus := &switchedBus{err: dbus.ErrUnavailable}
	var log bytes.Buffer
	notifier := app.NewSessionNotifier(dbus.NewClient(bus), &log)
	remind := func() error { return notifier.Notify(context.Background(), "In 10 min", "Standup", "normal") }

	for range 3 {
		if err := remind(); !errors.Is(err, dbus.ErrUnavailable) {
			t.Fatalf("Notify = %v, want ErrUnavailable", err)
		}
	}
	const line = "kaikid: could not show a reminder or timer notice: dbus notify: session dbus unavailable"
	if got := log.String(); strings.Count(got, line) != 1 || strings.Contains(got, "Standup") {
		t.Errorf("log = %q, want one line without the event", got)
	}

	bus.err = nil
	if err := remind(); err != nil {
		t.Fatal(err)
	}
	bus.err = dbus.ErrUnavailable
	_ = remind()
	if got := strings.Count(log.String(), line); got != 2 {
		t.Errorf("%d lines after a second outage, want 2", got)
	}
}
