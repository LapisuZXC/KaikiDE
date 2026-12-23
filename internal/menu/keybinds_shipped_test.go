package menu_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

var shippedBindRe = regexp.MustCompile(`(?m)^\s*hl\.bind\((.*?), hl\.dsp\..*description = "(\[[^"]+)"`)

// The reference must list every bind the defaults ship, except the hardware keys.
func TestKeybindsReferenceListsEveryShippedGroup(t *testing.T) {
	t.Parallel()

	modules, err := filepath.Glob("../../configs/defaults/hypr/keybinds/*.lua")
	if err != nil || len(modules) == 0 {
		t.Fatalf("no shipped keybind modules: (%v, %v)", modules, err)
	}
	var binds []hypripc.Bind
	want := make(map[string]string)
	for _, module := range modules {
		if filepath.Base(module) == "media.lua" {
			continue
		}
		raw, err := os.ReadFile(filepath.Clean(module))
		if err != nil {
			t.Fatalf("read %s: %v", module, err)
		}
		for _, m := range shippedBindRe.FindAllStringSubmatch(string(raw), -1) {
			// The real keys are Lua expressions; any distinct key does here.
			key := "F" + strconv.Itoa(len(binds)+1)
			binds = append(binds, described(luaBind(64, key, "exec_cmd", len(binds)), m[2]))
			want["SUPER+"+key] = m[2]
		}
	}

	var groups []string
	byKeys := keybindsByKeys(t, binds)
	for keys, description := range want {
		entry, ok := byKeys[keys]
		if !ok {
			t.Errorf("%q is not in the reference", description)
			continue
		}
		if !slices.Contains(groups, entry.Group) {
			groups = append(groups, entry.Group)
		}
	}
	slices.Sort(groups)
	if !slices.Equal(groups, []string{"Apps", "Kaiki", "Screenshots", "System", "Windows", "Workspaces"}) {
		t.Errorf("groups = %v", groups)
	}
}

func TestKeybindsAreNotHiddenByTheirWords(t *testing.T) {
	t.Parallel()

	byKeys := keybindsByKeys(t, []hypripc.Bind{
		described(luaBind(64, "I", "exec_cmd", 1), "[Apps] Eclipse IDE"),
		described(luaBind(64, "A", "exec_cmd", 2), "Audio mixer (pavucontrol)"),
		{Modmask: 64, Key: "u", Dispatcher: "exec", Arg: "wpctl set-mute @DEFAULT_AUDIO_SOURCE@ toggle"},
		described(luaBind(64, "O", "exec_cmd", 3), "[Hidden] Power menu"),
		described(luaBind(64, "XF86PowerOff", "exec_cmd", 4), "[System] Power menu"),
	})
	for _, keys := range []string{"SUPER+I", "SUPER+A", "SUPER+U"} {
		if _, ok := byKeys[keys]; !ok {
			t.Errorf("%s is not listed", keys)
		}
	}
	if len(byKeys) != 3 {
		t.Errorf("listed = %+v, want the hidden and the hardware key left out", byKeys)
	}
}
