package dbus_test

import (
	"context"
	"errors"
	"testing"

	godbus "github.com/godbus/dbus/v5"

	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// routedConn answers each D-Bus method with its own reply, the way a live bus does.
type routedConn struct {
	replies map[string][]any
	errs    map[string]error
	calls   []recordedCall
}

func (r *routedConn) CallWithContext(_ context.Context, dest, path, method string, args ...any) ([]any, error) {
	r.calls = append(r.calls, recordedCall{dest: dest, path: path, method: method, args: args})
	if err := r.errs[method]; err != nil {
		return nil, err
	}
	return r.replies[method], nil
}

func (r *routedConn) Close() error { return nil }

// liveGroupReply is the FullInputMethodGroupInfo body godbus decodes from fcitx5 5.1:
// name, default input method, default layout, properties, entries.
func liveGroupReply() []any {
	return []any{
		"Default", "mozc", "us", map[string]godbus.Variant{},
		[][]any{
			{"keyboard-us", "Keyboard - English (US)", "", "input-keyboard", "en", "en", "keyboard", true, "", map[string]godbus.Variant{}},
			{"mozc", "Mozc", "", "fcitx_mozc", "あ", "ja", "mozc", true, "", map[string]godbus.Variant{}},
		},
	}
}

func runningFcitx() *routedConn {
	return &routedConn{replies: map[string][]any{
		"org.freedesktop.DBus.NameHasOwner":                    {true},
		"org.fcitx.Fcitx.Controller1.CurrentInputMethodGroup":  {"Default"},
		"org.fcitx.Fcitx.Controller1.CurrentInputMethod":       {"mozc"},
		"org.fcitx.Fcitx.Controller1.FullInputMethodGroupInfo": liveGroupReply(),
		"org.fcitx.Fcitx.Controller1.SetCurrentIM":             {},
	}}
}

func TestFcitxGroupDecodesTheCurrentGroup(t *testing.T) {
	t.Parallel()

	conn := runningFcitx()
	g, err := dbus.NewClient(conn).FcitxGroup(context.Background())
	if err != nil {
		t.Fatalf("FcitxGroup: %v", err)
	}
	if g.Name != "Default" || g.Current != "mozc" || g.DefaultLayout != "us" || len(g.Methods) != 2 {
		t.Fatalf("group = %+v", g)
	}
	want := dbus.FcitxInputMethod{Name: "mozc", Title: "Mozc", Label: "あ", Language: "ja", Addon: "mozc"}
	if g.Methods[1] != want {
		t.Errorf("methods[1] = %+v, want %+v", g.Methods[1], want)
	}
	last := conn.calls[len(conn.calls)-1]
	if last.dest != "org.fcitx.Fcitx5" || last.path != "/controller" {
		t.Errorf("fcitx call target = %+v", last)
	}
}

func TestFcitxGroupNeverActivatesAStoppedFcitx(t *testing.T) {
	t.Parallel()

	// fcitx5 ships a D-Bus activation file: calling it directly would start it.
	conn := &routedConn{replies: map[string][]any{"org.freedesktop.DBus.NameHasOwner": {false}}}
	if _, err := dbus.NewClient(conn).FcitxGroup(context.Background()); !errors.Is(err, dbus.ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	if len(conn.calls) != 1 || conn.calls[0].args[0] != "org.fcitx.Fcitx5" {
		t.Errorf("calls = %+v, want only NameHasOwner(org.fcitx.Fcitx5)", conn.calls)
	}
}

func TestFcitxGroupRejectsMalformedReplies(t *testing.T) {
	t.Parallel()

	conn := runningFcitx()
	conn.replies["org.fcitx.Fcitx.Controller1.FullInputMethodGroupInfo"] = []any{"Default", "mozc", "us", map[string]godbus.Variant{}, "oops"}
	if _, err := dbus.NewClient(conn).FcitxGroup(context.Background()); !errors.Is(err, dbus.ErrProtocol) {
		t.Errorf("err = %v, want ErrProtocol", err)
	}
	conn = runningFcitx()
	conn.errs = map[string]error{"org.fcitx.Fcitx.Controller1.CurrentInputMethod": errBusDown}
	if _, err := dbus.NewClient(conn).FcitxGroup(context.Background()); !errors.Is(err, errBusDown) {
		t.Errorf("err = %v, want errBusDown", err)
	}
}

func TestFcitxSetInputMethod(t *testing.T) {
	t.Parallel()

	conn := runningFcitx()
	if err := dbus.NewClient(conn).FcitxSetInputMethod(context.Background(), "keyboard-us"); err != nil {
		t.Fatalf("FcitxSetInputMethod: %v", err)
	}
	last := conn.calls[len(conn.calls)-1]
	if last.method != "org.fcitx.Fcitx.Controller1.SetCurrentIM" || len(last.args) != 1 || last.args[0] != "keyboard-us" {
		t.Errorf("set call = %+v", last)
	}
	stopped := &routedConn{replies: map[string][]any{"org.freedesktop.DBus.NameHasOwner": {false}}}
	if err := dbus.NewClient(stopped).FcitxSetInputMethod(context.Background(), "mozc"); !errors.Is(err, dbus.ErrUnavailable) {
		t.Errorf("stopped err = %v, want ErrUnavailable", err)
	}
	var nilClient *dbus.Client
	if _, err := nilClient.FcitxGroup(context.Background()); !errors.Is(err, dbus.ErrUnavailable) {
		t.Errorf("nil client err = %v, want ErrUnavailable", err)
	}
}

func TestWatchFcitxReportsSwitchesAndGroupChanges(t *testing.T) {
	t.Parallel()

	conn := newSystemConn(nil)
	calls := make(chan struct{}, 8)
	done := make(chan error, 1)
	go func() { done <- dbus.NewClient(conn).WatchFcitx(t.Context(), func() { calls <- struct{}{} }) }()
	<-conn.subscribed
	for _, name := range []string{
		"org.kde.StatusNotifierItem.NewIcon",
		"org.freedesktop.DBus.NameAcquired", // the bus sends it to every connection
		"org.fcitx.Fcitx.Controller1.InputMethodGroupsChanged",
	} {
		conn.ch <- &godbus.Signal{Name: name}
	}
	close(conn.ch)
	if err := <-done; !errors.Is(err, dbus.ErrUnavailable) {
		t.Errorf("WatchFcitx after the bus went = %v, want ErrUnavailable", err)
	}
	if got := len(calls); got != 2 {
		t.Errorf("changed was called %d times, want 2", got)
	}
}

func TestWatchFcitxNeedsAConnectionWithSignals(t *testing.T) {
	t.Parallel()

	if err := dbus.NewClient(runningFcitx()).WatchFcitx(t.Context(), func() {}); !errors.Is(err, dbus.ErrUnavailable) {
		t.Errorf("WatchFcitx = %v, want ErrUnavailable", err)
	}
}
