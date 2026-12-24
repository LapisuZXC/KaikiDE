package app_test

import (
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/dbus"
)

// Everything a sender asks for must reach the notification service: a hint
// dropped here (suppress-sound was) is silently ignored.
func TestIncomingFromRequestCarriesEveryField(t *testing.T) {
	t.Parallel()
	got := app.IncomingFromRequest(dbus.NotifyRequest{
		ReplacesID: 7, AppName: "Grim", DesktopEntry: "grim", AppIcon: "camera", Summary: "s", Body: "b",
		ImagePath: "/tmp/i.png", Actions: []dbus.NotifyAction{{ID: "open", Label: "Open"}}, Urgency: 2, ExpireMS: 900,
		Transient: true, Resident: true, HasReply: true, ReplyPlaceholder: "Reply", SuppressSound: true, Sound: "/tmp/s.wav",
	})
	want := notify.Incoming{
		ReplacesID: 7, AppName: "Grim", DesktopEntry: "grim", AppIcon: "camera", Summary: "s", Body: "b",
		Image: "/tmp/i.png", Actions: []notify.Action{{ID: "open", Label: "Open"}}, Urgency: notify.UrgencyCritical, ExpireMS: 900,
		Transient: true, Resident: true, HasReply: true, ReplyPlaceholder: "Reply", SuppressSound: true, Sound: "/tmp/s.wav",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("incoming = %+v\nwant %+v", got, want)
	}
}
