package protocol_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

func TestGoldenWireEncodingAndDecoding(t *testing.T) {
	t.Parallel()

	req, err := protocol.NewRequest(7, "v1/subscribe", protocol.SubscribeParams{
		Topics: []protocol.Topic{"pomodoro", "theme"},
	})
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	assertMatchesGolden(t, "request_subscribe.golden.json", req)

	decodedReq, rpcErr := protocol.DecodeRequest(readTestFile(t, "testdata/request_subscribe.golden.json"))
	if rpcErr != nil || decodedReq.Method != "v1/subscribe" || string(decodedReq.ID) != "7" {
		t.Fatalf("DecodeRequest golden = (%+v, %v)", decodedReq, rpcErr)
	}

	resp, err := protocol.NewResultResponse(json.RawMessage("7"), protocol.PingResult{
		Version:         "0.1.0",
		ProtocolVersion: "1.0",
		UptimeSec:       42,
	})
	if err != nil {
		t.Fatalf("NewResultResponse: %v", err)
	}
	assertMatchesGolden(t, "response_ping.golden.json", resp)

	errResp := protocol.NewErrorResponse(nil, -32601, "method not found", json.RawMessage(nil))
	assertMatchesGolden(t, "response_error.golden.json", errResp)

	payload := protocol.WaybarPayload{
		Text:       "󱎫 24:59",
		Tooltip:    "Focus session",
		Class:      "focus",
		Percentage: 1,
	}
	assertEventMatchesGolden(t, "event_pomodoro.golden.json", "pomodoro", "tick", payload)
}

func TestGoldenResyncEvent(t *testing.T) {
	t.Parallel()

	assertEventMatchesGolden(t, "event_resync.golden.json", "notify", protocol.EventTypeResync, nil)
}

func assertEventMatchesGolden(t *testing.T, golden string, topic protocol.Topic, eventType string, data any) {
	t.Helper()
	line, err := protocol.EncodeEvent(topic, eventType, time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), data)
	if err != nil {
		t.Fatalf("EncodeEvent: %v", err)
	}
	assertMatchesGolden(t, golden, json.RawMessage(line))
}

// The settings writes take patches: a request names only the fields it
// changes. These fixtures are the smallest such requests; internal/app sends
// the same files to a running kaikid to pin what they do.
func TestGoldenSettingsPatchRequests(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		golden string
		id     int64
		method string
		params string
	}{
		{"request_anim_set_patch.golden.json", 8, protocol.MethodAnimSet, `{"blur_enabled":false,"no_apply":true}`},
		{"request_overlay_set_patch.golden.json", 9, protocol.MethodOverlaySet, `{"clock":{"size":"L"}}`},
		{"request_notify_settings_patch.golden.json", 10, protocol.MethodNotifySettings, `{"popup":{"max":2}}`},
		// A listed file is opened by its id; the request has no path.
		{"request_config_open.golden.json", 11, protocol.MethodConfigOpen, `{"id":"hypr/user.lua"}`},
		{"request_theme_ui_set_patch.golden.json", 12, protocol.MethodThemeUISet, `{"radius":8}`},
		{"request_desktop_set_patch.golden.json", 13, protocol.MethodDesktopSet, `{"osd":{"volume_step":2}}`},
		// A task is named by its line number and the line the client was shown.
		{"request_calendar_delete.golden.json", 14, protocol.MethodCalendarDelete, `{"day":"2026-12-11","line_idx":7,"line":"- [ ] 14:00-15:30 Review"}`},
		// kaikid opens a file link: it decides whether the file may be opened.
		{"request_notify_open.golden.json", 15, protocol.MethodNotifyOpen, `{"link":"file:///tmp/shot.png"}`},
		// An application is started by its id; the request has no command.
		{"request_launcher_launch.golden.json", 16, protocol.MethodLauncherLaunch, `{"id":"firefox"}`},
	} {
		req, err := protocol.NewRequest(tc.id, tc.method, json.RawMessage(tc.params))
		if err != nil {
			t.Fatalf("NewRequest(%s): %v", tc.method, err)
		}
		assertMatchesGolden(t, tc.golden, req)

		decoded, rpcErr := protocol.DecodeRequest(readTestFile(t, filepath.Join("testdata", tc.golden)))
		if rpcErr != nil || decoded.Method != tc.method || string(decoded.Params) != tc.params {
			t.Errorf("DecodeRequest(%s) = (%+v, %v)", tc.golden, decoded, rpcErr)
		}
	}
}

func TestRPCErrorFormattingAndDataHandling(t *testing.T) {
	t.Parallel()

	errResp := protocol.NewErrorResponse(nil, -32601, "method not found", json.RawMessage(nil))
	if errResp.Error.Error() != "rpc error -32601: method not found" {
		t.Errorf("RPCError.Error() = %q", errResp.Error.Error())
	}

	withData := protocol.NewErrorResponse(json.RawMessage("2"), -32001, "missing", json.RawMessage(`{"id":"orchid"}`))
	encoded, err := protocol.EncodeLine(withData)
	if err != nil || !strings.Contains(string(encoded), `"data":{"id":"orchid"}`) {
		t.Errorf("error with data = (%q, %v)", string(encoded), err)
	}
}

// The `sources` object of the status replies: field name to layer and file.
// The hub and other clients read it, so its shape is pinned here.
func TestStatusSourcesGolden(t *testing.T) {
	t.Parallel()

	type clock struct {
		Enabled bool   `json:"enabled"`
		Style   string `json:"style"`
	}
	const file = "/home/u/.config/kaiki/overlay.json"
	resp, err := protocol.NewResultResponse(json.RawMessage("3"), struct {
		Clock   clock          `json:"clock"`
		Sources origin.Sources `json:"sources"`
	}{
		Clock: clock{Style: "cyber"},
		Sources: origin.Sources{
			"clock.enabled":  {Layer: origin.User, File: file},
			"clock.position": {Layer: origin.Default},
			"clock.size":     {Layer: origin.Theme, File: "/home/u/.config/kaiki/themes/kage.json", Theme: "kage", ShadowsBuiltin: true},
			"clock.style":    {Layer: origin.UserTheme, File: file, Theme: "kage"},
		},
	})
	if err != nil {
		t.Fatalf("NewResultResponse: %v", err)
	}
	assertMatchesGolden(t, "response_status_sources.golden.json", resp)
}

// The reply of v1/theme.cursors: the settings hub shows the PNGs by path.
func TestThemeCursorsGolden(t *testing.T) {
	t.Parallel()

	type shape struct {
		Shape string `json:"shape"`
		Path  string `json:"path"`
	}
	type cursor struct {
		Name    string  `json:"name"`
		Preview string  `json:"preview"`
		Shapes  []shape `json:"shapes"`
	}
	const dir = "/home/u/.cache/kaiki/cursor-previews/Bibata-Modern-Ice/"
	resp, err := protocol.NewResultResponse(json.RawMessage("14"), struct {
		Cursors []cursor `json:"cursors"`
	}{Cursors: []cursor{
		{Name: "Bibata-Modern-Ice", Preview: dir + "arrow-0123456789abcdef.png", Shapes: []shape{
			{Shape: "arrow", Path: dir + "arrow-0123456789abcdef.png"},
			{Shape: "pointer", Path: dir + "pointer-fedcba9876543210.png"},
		}},
		// A theme none of whose cursors could be read.
		{Name: "Broken", Shapes: []shape{}},
	}})
	if err != nil {
		t.Fatalf("NewResultResponse: %v", err)
	}
	assertMatchesGolden(t, "response_theme_cursors.golden.json", resp)
}

func TestDecodeRequestValidationErrors(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		line     string
		wantCode int
		wantID   string
	}{
		{"empty line", "   \n", -32700, ""},
		{"malformed non-object", "bad-json", -32700, ""},
		{"broken json", "{bad", -32700, ""},
		{"json null", "null", -32600, ""},
		{"json array", "[]", -32600, ""},
		{"wrong field type", `{"jsonrpc":2,"method":"v1/ping"}`, -32600, ""},
		{"object id rejected", `{"jsonrpc":"2.0","id":{},"method":"v1/ping"}`, -32600, ""},
		{"bool id rejected", `{"jsonrpc":"2.0","id":true,"method":"v1/ping"}`, -32600, ""},
		{"wrong jsonrpc preserves id", `{"jsonrpc":"1.0","id":9,"method":"v1/ping"}`, -32600, "9"},
		{"missing method preserves id", `{"jsonrpc":"2.0","id":"req-1"}`, -32600, `"req-1"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req, rpcErr := protocol.DecodeRequest([]byte(tc.line))
			if rpcErr == nil || rpcErr.Code != tc.wantCode {
				t.Errorf("DecodeRequest(%q) err = %v, want code %d", tc.line, rpcErr, tc.wantCode)
			}
			if string(req.ID) != tc.wantID {
				t.Errorf("DecodeRequest(%q) preserved ID = %q, want %q", tc.line, string(req.ID), tc.wantID)
			}
		})
	}
}

func TestValidTopicAndSchemasAreValidJSON(t *testing.T) {
	t.Parallel()

	var schema struct {
		Defs struct {
			Topic struct {
				Enum []protocol.Topic `json:"enum"`
			} `json:"Topic"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(readTestFile(t, "schemas/v1/events.schema.json"), &schema); err != nil {
		t.Fatal(err)
	}
	if got, want := schema.Defs.Topic.Enum, protocol.Topics(); !slices.Equal(got, want) {
		t.Errorf("topics in events.schema.json = %v, want those of the protocol: %v", got, want)
	}
	for _, topic := range protocol.Topics() {
		if !protocol.ValidTopic(topic) {
			t.Errorf("ValidTopic(%q) = false, want true", topic)
		}
	}
	if protocol.ValidTopic("unknown") {
		t.Errorf("ValidTopic(unknown) = true, want false")
	}

	for _, rel := range []string{"schemas/v1/envelope.schema.json", "schemas/v1/events.schema.json"} {
		raw := readTestFile(t, rel)
		var dst map[string]any
		if err := json.Unmarshal(raw, &dst); err != nil {
			t.Errorf("schema %s invalid JSON: %v", rel, err)
		}
	}
}

func assertMatchesGolden(t *testing.T, goldenName string, payload any) {
	t.Helper()
	got, err := protocol.EncodeLine(payload)
	if err != nil {
		t.Fatalf("EncodeLine(%s): %v", goldenName, err)
	}
	want := readTestFile(t, filepath.Join("testdata", goldenName))
	if !bytes.Equal(got, want) {
		t.Errorf("%s mismatch:\ngot:  %s\nwant: %s", goldenName, string(got), string(want))
	}
}

func readTestFile(t *testing.T, rel string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Clean(rel))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return raw
}
