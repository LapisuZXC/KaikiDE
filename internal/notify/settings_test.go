package notify_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/origin"
)

func settingsKeys(t *testing.T, raw string) map[string]json.RawMessage {
	t.Helper()
	keys := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(raw), &keys); err != nil {
		t.Fatalf("test settings %s: %v", raw, err)
	}
	return keys
}

func TestParseSettingsDefaultsAndValues(t *testing.T) {
	for _, tc := range []struct {
		name, raw string
		want      notify.Settings
	}{
		{"an empty file is the defaults", `{}`,
			notify.Settings{Layout: "talismans", LayoutChoice: "follow", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 7000, Max: 4}}},
		{"every key set", `{"layout":"stacks","history":false,"popup":{"low_ms":2000,"normal_ms":10000,"max":2}}`,
			notify.Settings{Layout: "stacks", LayoutChoice: "stacks", History: false, Popup: notify.Popup{LowMS: 2000, NormalMS: 10000, Max: 2}}},
		{"a popup key left out keeps its default", `{"popup":{"max":6}}`,
			notify.Settings{Layout: "talismans", LayoutChoice: "follow", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 7000, Max: 6}}},
		// A hand edit past the range still gives a popup that fits the screen.
		{"values past the range are clamped", `{"popup":{"low_ms":5,"normal_ms":900000,"max":40}}`,
			notify.Settings{Layout: "talismans", LayoutChoice: "follow", History: true, Popup: notify.Popup{LowMS: 1000, NormalMS: 60000, Max: 6}}},
		// As before popup settings: an unknown layout is talismans, and only
		// an explicit false turns the history off.
		{"an unknown layout and a non-boolean history", `{"layout":"grid","history":"no"}`,
			notify.Settings{Layout: "talismans", LayoutChoice: "follow", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 7000, Max: 4}}},
		{"null popup", `{"popup":null}`,
			notify.Settings{Layout: "talismans", LayoutChoice: "follow", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 7000, Max: 4}}},
		// The default's name is a choice too: it stays when the style changes.
		{"talismans spelled out", `{"layout":"talismans"}`,
			notify.Settings{Layout: "talismans", LayoutChoice: "talismans", History: true, Popup: notify.Popup{LowMS: 4000, NormalMS: 7000, Max: 4}}},
	} {
		got, err := notify.ParseSettings(settingsKeys(t, tc.raw))
		if err != nil || got != tc.want {
			t.Errorf("%s: ParseSettings(%s) = %+v, %v; want %+v", tc.name, tc.raw, got, err, tc.want)
		}
	}
}

func TestParseSettingsRejectsABrokenPopup(t *testing.T) {
	for _, raw := range []string{
		`{"popup":5}`,
		`{"popup":[]}`,
		`{"popup":{"max":"four"}}`,
		`{"popup":{"low_ms":1.5}}`,
	} {
		if _, err := notify.ParseSettings(settingsKeys(t, raw)); !errors.Is(err, notify.ErrBadSettings) {
			t.Errorf("ParseSettings(%s) err = %v, want ErrBadSettings", raw, err)
		}
	}
}

func intPtr(v int) *int { return &v }

func TestSettingsPatchChangesOnlyWhatItNames(t *testing.T) {
	keys := settingsKeys(t, `{"layout":"stacks","rules":{"telegram":{"mute":true}},"popup":{"low_ms":2000,"note":"mine"},"future":1}`)
	patch := notify.SettingsPatch{Popup: &notify.PopupPatch{Max: intPtr(2)}}
	if err := patch.Apply(keys); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got, err := json.Marshal(keys)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"future":1,"layout":"stacks","popup":{"low_ms":2000,"max":2,"note":"mine"},"rules":{"telegram":{"mute":true}}}`
	if string(got) != want {
		t.Errorf("after the patch:\n got %s\nwant %s", got, want)
	}

	layout, off := "talismans", false
	if err := (notify.SettingsPatch{Layout: &layout, History: &off, Popup: &notify.PopupPatch{LowMS: intPtr(3000), NormalMS: intPtr(9000)}}).Apply(keys); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	st, err := notify.ParseSettings(keys)
	wantSt := notify.Settings{Layout: "talismans", LayoutChoice: "talismans", History: false, Popup: notify.Popup{LowMS: 3000, NormalMS: 9000, Max: 2}}
	if err != nil || st != wantSt {
		t.Errorf("settings = %+v, %v; want %+v", st, err, wantSt)
	}
}

func TestSettingsPatchResetKeepsTheRules(t *testing.T) {
	keys := settingsKeys(t, `{"layout":"stacks","history":false,"popup":{"max":1},"rules":{"telegram":{"mute":true}}}`)
	layout := "stacks"
	// A reset that also names a field: the field is set on top of the defaults.
	if err := (notify.SettingsPatch{Reset: notify.Reset{All: true}, Layout: &layout}).Apply(keys); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	got, _ := json.Marshal(keys)
	if want := `{"layout":"stacks","rules":{"telegram":{"mute":true}}}`; string(got) != want {
		t.Errorf("after reset:\n got %s\nwant %s", got, want)
	}
}

func TestSettingsPatchRefusesBadValues(t *testing.T) {
	grid := "grid"
	for name, patch := range map[string]notify.SettingsPatch{
		"an unknown layout":       {Layout: &grid},
		"low_ms under a second":   {Popup: &notify.PopupPatch{LowMS: intPtr(999)}},
		"normal_ms over a minute": {Popup: &notify.PopupPatch{NormalMS: intPtr(60001)}},
		"no popups at all":        {Popup: &notify.PopupPatch{Max: intPtr(0)}},
		"more than fit":           {Popup: &notify.PopupPatch{Max: intPtr(7)}},
	} {
		keys := settingsKeys(t, `{"layout":"stacks"}`)
		if err := patch.Apply(keys); !errors.Is(err, notify.ErrBadSettings) {
			t.Errorf("%s: err = %v, want ErrBadSettings", name, err)
		}
		if got, _ := json.Marshal(keys); string(got) != `{"layout":"stacks"}` {
			t.Errorf("%s: a refused patch changed the settings to %s", name, got)
		}
	}
	// A popup value that is not an object is the user's to fix, not to replace.
	keys := settingsKeys(t, `{"popup":5}`)
	if err := (notify.SettingsPatch{Popup: &notify.PopupPatch{Max: intPtr(2)}}).Apply(keys); !errors.Is(err, notify.ErrBadSettings) {
		t.Errorf("patch over a broken popup: err = %v, want ErrBadSettings", err)
	}
}

func TestSettingsStatusCarriesDefaultsAndRanges(t *testing.T) {
	st := notify.StatusOf(notify.Settings{Layout: "stacks", LayoutChoice: "stacks", History: false, Popup: notify.Popup{LowMS: 2000, NormalMS: 9000, Max: 2}}, "talismans")
	got, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"layout":"stacks","history":false,"popup":{"low_ms":2000,"normal_ms":9000,"max":2,"fullscreen":false},"layout_choice":"stacks",` +
		`"defaults":{"layout":"talismans","history":true,"popup":{"low_ms":4000,"normal_ms":7000,"max":4,"fullscreen":false}},` +
		`"layouts":["follow","talismans","stacks"],` +
		`"ranges":{"popup_ms":{"min":1000,"max":60000},"popup_max":{"min":1,"max":6}}}`
	if string(got) != want {
		t.Errorf("status:\n got %s\nwant %s", got, want)
	}
}

func TestSettingsSourcesMarkWhatDiffersFromTheDefaults(t *testing.T) {
	s := notify.DefaultSettings()
	s.History = false
	s.Popup.Max = 2
	def := origin.Source{Layer: origin.Default}
	mine := origin.Source{Layer: origin.User, File: "/c/notifications.json"}
	want := origin.Sources{
		"layout": def, "history": mine,
		"popup.low_ms": def, "popup.normal_ms": def, "popup.max": mine, "popup.fullscreen": def,
	}
	if got := s.Sources("/c/notifications.json"); !reflect.DeepEqual(got, want) {
		t.Errorf("Sources = %+v, want %+v", got, want)
	}
}

func TestALayoutThatIsNotChosenFollows(t *testing.T) {
	for raw, want := range map[string]string{`{}`: "stacks", `{"layout":"grid"}`: "stacks", `{"layout":"talismans"}`: "talismans"} {
		s, err := notify.ParseSettings(settingsKeys(t, raw))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Following("stacks").Layout; got != want {
			t.Errorf("%s under a style of stacks = %q, want %q", raw, got, want)
		}
	}
	keys := settingsKeys(t, `{"layout":"stacks","rules":[]}`)
	follow := "follow"
	if err := (notify.SettingsPatch{Layout: &follow}).Apply(keys); err != nil {
		t.Fatal(err)
	}
	if _, there := keys["layout"]; there || len(keys) != 1 {
		t.Errorf("after choosing follow the file holds %v, want the rules alone", keys)
	}
}

func TestPopupsOverFullscreenSetting(t *testing.T) {
	keys := settingsKeys(t, `{}`)
	on := true
	if err := (notify.SettingsPatch{Popup: &notify.PopupPatch{Fullscreen: &on}}).Apply(keys); err != nil {
		t.Fatal(err)
	}
	if st, err := notify.ParseSettings(keys); err != nil || !st.Popup.Fullscreen || st.Popup.Max != 4 {
		t.Errorf("settings = %+v, %v, want fullscreen on and the rest at the defaults", st, err)
	}
	if err := (notify.SettingsPatch{Reset: notify.Reset{Fields: []string{"popup.fullscreen"}}}).Apply(keys); err != nil {
		t.Fatal(err)
	}
	if _, left := keys["popup"]; left {
		t.Errorf("keys after the reset = %s, want no popup", keys["popup"])
	}
}
