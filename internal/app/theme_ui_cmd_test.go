package app_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

// The hub sends one changed field per key press. Each lands, the shell hears
// of it on the theme topic, and the look follows the theme through a switch
// away and back.
func TestDaemonThemeUISetTakesPartialPatches(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	addBaseThemes(t)
	mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": "kage", "no_notify": true}, nil)
	sub := subscribeOnOwnConn(t, cfgDir, protocol.TopicTheme)

	var st theme.UIStatus
	mustCall(t, client, protocol.MethodThemeUISet, goldenParams(t, "request_theme_ui_set_patch.golden.json", protocol.MethodThemeUISet), &st)
	assertNextEvent(t, sub, protocol.TopicTheme, "ui_updated")
	mustCall(t, client, protocol.MethodThemeUISet, map[string]any{"border_width": 3}, &st)
	if st.ThemeID != "kage" || st.Values.Radius != 8 || st.Values.BorderWidth != 3 || st.Defaults.Radius != 14 ||
		!slices.Equal(st.Overridden, []string{"radius", "border_width"}) {
		t.Errorf("after two patches = %+v, want kage with radius 8 and border 3", st)
	}

	var cur theme.ResolvedTheme
	for _, id := range []string{"yomi", "kage"} {
		mustCall(t, client, protocol.MethodThemeSwitch, map[string]any{"target": id, "no_notify": true}, nil)
		mustCall(t, client, protocol.MethodThemeCurrent, nil, &cur)
		if want := map[string]int{"yomi": 4, "kage": 8}[id]; cur.ID != id || cur.UI.Radius != want {
			t.Errorf("theme.current after switching to %s = %s radius %d, want %d", id, cur.ID, cur.UI.Radius, want)
		}
	}

	// A hand edit shows on the next status.
	if err := os.WriteFile(filepath.Join(cfgDir, "ui.json"), []byte(`{"themes": {"kage": {"layout": "shrine"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mustCall(t, client, protocol.MethodThemeUIStatus, nil, &st)
	if st.Values.Layout != "shrine" || st.Values.Radius != 14 {
		t.Errorf("status after a hand edit = %+v, want layout shrine and the theme's radius", st.Values)
	}

	mustCall(t, client, protocol.MethodThemeUISet, map[string]any{"radius": 4, "reset": []string{"layout"}}, &st)
	if st.Values.Layout != "glass" || st.Values.Radius != 4 {
		t.Errorf("after resetting the layout row = %+v", st.Values)
	}
	mustCall(t, client, protocol.MethodThemeUISet, map[string]any{"reset_theme": true, "radius": 30}, &st)
	if len(st.Overridden) != 0 || st.Values != st.Defaults {
		t.Errorf("after reset_theme = %+v, want the theme's own look", st)
	}

	err := client.Call(context.Background(), protocol.MethodThemeUISet, map[string]any{"radius": 99}, nil)
	var rpcErr *protocol.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != protocol.CodeInvalidParams {
		t.Errorf("ui_set radius 99 err = %v, want invalid_params", err)
	}
}

// The CLI covers every field the hub writes, with or without kaikid.
func TestRunCLIThemeUICoversEveryField(t *testing.T) {
	for _, withDaemon := range []bool{true, false} {
		name := "fallback"
		if withDaemon {
			name = "daemon"
		}
		t.Run(name, func(t *testing.T) {
			var cfgDir string
			if withDaemon {
				_, cfgDir = settingsDaemon(t)
			} else {
				cfgDir = filepath.Join(setupIsolatedEnv(t), "config", "kaiki")
			}
			// The home of the isolated environment is the directory above config/.
			cursorDir := filepath.Join(filepath.Dir(filepath.Dir(cfgDir)), ".local", "share", "icons", "TestCursor", "cursors")
			if err := os.MkdirAll(cursorDir, 0o750); err != nil {
				t.Fatal(err)
			}

			run := func(wantCode int, args ...string) theme.UIStatus {
				t.Helper()
				var stdout, stderr bytes.Buffer
				code := app.RunCLI(context.Background(), append([]string{"theme", "--json", "ui"}, args...), &stdout, &stderr)
				if code != wantCode {
					t.Fatalf("theme ui %v code=%d err=%q", args, code, stderr.String())
				}
				var st theme.UIStatus
				if code == 0 {
					if err := json.Unmarshal(stdout.Bytes(), &st); err != nil {
						t.Fatalf("theme ui %v printed %q: %v", args, stdout.String(), err)
					}
				}
				return st
			}

			run(0, "set", "--theme=kage", "--radius=8")
			st := run(0, "set", "--theme=kage", "--border-width=2", "--glow=0.4", "--layout=ledger", "--cursor=TestCursor", "--cursor-size=32", "--launcher=eyes")
			want := theme.UISettings{Radius: 8, BorderWidth: 2, GlowIntensity: 0.4, Layout: "ledger", Cursor: "TestCursor", CursorSize: 32, Launcher: "eyes"}
			if st.Values != want || !slices.Equal(st.Overridden, theme.UIFields()) {
				t.Errorf("after setting every field = %+v (overridden %v), want %+v", st.Values, st.Overridden, want)
			}
			if raw := readSettings(t, cfgDir, "ui.json"); !strings.Contains(raw, `"radius": 8`) || !strings.Contains(raw, `"cursor": "TestCursor"`) {
				t.Errorf("ui.json:\n%s", raw)
			}

			st = run(0, "reset", "--theme=kage", "radius", "cursor")
			if st.Values.Radius != 14 || st.Values.Cursor != "Bibata-Modern-Classic" || st.Values.Layout != "ledger" {
				t.Errorf("after resetting two fields = %+v", st.Values)
			}
			if st = run(0, "status", "--theme=kage"); st.Values.BorderWidth != 2 || st.ThemeID != "kage" {
				t.Errorf("status = %+v", st)
			}
			st = run(0, "reset", "--theme=kage")
			if len(st.Overridden) != 0 {
				t.Errorf("after a full reset overridden = %v", st.Overridden)
			}

			run(1, "set", "--theme=kage", "--radius=99")
			run(2, "set", "--theme=kage")
			run(2, "set", "--radius=eight")
			run(2, "reset", "--bogus")
			run(2, "frobnicate")
		})
	}
}

func TestRunCLIThemeUIStatusText(t *testing.T) {
	setupIsolatedEnv(t)
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"theme", "ui", "set", "--theme=kage", "--radius=8"}, &stdout, &stderr); code != 0 {
		t.Fatalf("theme ui set code=%d err=%q", code, stderr.String())
	}
	stdout.Reset()
	if code := app.RunCLI(context.Background(), []string{"theme", "ui", "--theme=kage"}, &stdout, &stderr); code != 0 {
		t.Fatalf("theme ui code=%d err=%q", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"Theme kage", "radius", "8", "(theme: 14)", "border_width", "ui.json"} {
		if !strings.Contains(out, want) {
			t.Errorf("status text lacks %q:\n%s", want, out)
		}
	}
}

// The hub's cursor picker: every installed cursor theme comes with PNGs kaikid
// rendered into its cache, in the shape the golden reply pins.
func TestDaemonThemeCursorsRendersPreviews(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	home := filepath.Dir(filepath.Dir(cfgDir))
	cursors := filepath.Join(home, ".local", "share", "icons", "HubCursor", "cursors")
	if err := os.MkdirAll(cursors, 0o750); err != nil {
		t.Fatal(err)
	}
	// One opaque white pixel of the nominal size 32, as an Xcursor file.
	var file []byte
	for _, w := range []uint32{0x72756358, 16, 0x10000, 1, 0xfffd0002, 32, 28, 36, 0xfffd0002, 32, 1, 1, 1, 0, 0, 0, 0xffffffff} {
		file = binary.LittleEndian.AppendUint32(file, w)
	}
	if err := os.WriteFile(filepath.Join(cursors, "left_ptr"), file, 0o600); err != nil {
		t.Fatal(err)
	}

	var raw json.RawMessage
	mustCall(t, client, protocol.MethodThemeCursors, nil, &raw)
	var res struct {
		Cursors []theme.CursorPreview `json:"cursors"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	var st theme.UIStatus
	mustCall(t, client, protocol.MethodThemeUIStatus, nil, &st)
	for _, c := range res.Cursors {
		// The picker's rows are the status's names; the previews are found by name.
		if !slices.Contains(st.Cursors, c.Name) {
			t.Errorf("theme.cursors lists %q, which ui_status does not: %v", c.Name, st.Cursors)
		}
		if c.Name != "HubCursor" {
			continue
		}
		wantDir := filepath.Join(home, "cache", "kaiki", "cursor-previews", "HubCursor")
		if len(c.Shapes) != 1 || c.Shapes[0].Shape != "arrow" || c.Preview != c.Shapes[0].Path || filepath.Dir(c.Preview) != wantDir {
			t.Errorf("HubCursor = %+v, want one arrow in %s", c, wantDir)
		}
		if png, err := os.ReadFile(filepath.Clean(c.Preview)); err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
			t.Errorf("preview %s is not a PNG: %v", c.Preview, err)
		}
		if !strings.Contains(string(raw), `{"shape":"arrow","path":"`+c.Preview+`"}`) {
			t.Errorf("reply = %s, want the golden reply's field names", raw)
		}
		return
	}
	t.Errorf("theme.cursors = %s, want HubCursor in it", raw)
}
