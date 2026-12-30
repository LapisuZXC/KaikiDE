package feature_test

import (
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/feature"
)

func TestAutostartKnowsTheRecordersWhateverTheirFlags(t *testing.T) {
	t.Parallel()
	part, ok := feature.ByID(feature.Clipboard)
	if !ok {
		t.Fatal("the clipboard cannot be switched")
	}
	for command, want := range map[string]bool{
		"wl-paste --type text --watch cliphist store":              true,
		"wl-paste --watch cliphist store":                          true,
		"/usr/bin/wl-paste -w /usr/bin/cliphist store":             true,
		"wl-paste --watch cliphist -max-items 50 store":            true,
		"uwsm app -- wl-paste --type image --watch cliphist store": true,
		"wl-paste --watch sh -c 'cliphist store'":                  true,
		"wl-paste --watch cliphist list":                           false,
		"wl-paste --watch my-recorder store":                       false,
		"wl-paste":                                                 false,
		"cliphist store":                                           false,
		"notify-send wl-paste cliphist store":                      false,
		"":                                                         false,
	} {
		if got := part.Autostart.Starts(command); got != want {
			t.Errorf("%q: %v, want %v", command, got, want)
		}
	}
	for _, command := range part.Autostart.Commands {
		if !part.Autostart.Starts(command) {
			t.Errorf("its own command %q is not recognised", command)
		}
	}
	if (feature.Autostart{}).Starts("waybar") {
		t.Error("a part without a program claims one")
	}
}
