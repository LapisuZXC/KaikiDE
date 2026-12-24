package app_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/desktop"
	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/origin"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// What each pair of files on disk looks like. The rows without a style are the
// upgrades: the notifications and the apps hub, which followed them, look as
// they did before there was a style.
func TestStyleAndLayoutInForce(t *testing.T) {
	const def, fromDesktop, fromNotify = "", "desktop.json", "notifications.json"
	for _, tc := range []struct {
		name, desktop, notify string
		style, styleFrom      string
		layout, choice        string
	}{
		{"no files", "", "", "kaiki", def, "talismans", "follow"},
		{"layout stacks", "", `{"layout":"stacks"}`, "plain", fromNotify, "stacks", "stacks"},
		{"layout talismans", "", `{"layout":"talismans"}`, "kaiki", fromNotify, "talismans", "talismans"},
		{"other settings only", `{"idle":{"lock":600}}`, `{"history":false}`, "kaiki", def, "talismans", "follow"},
		{"an unknown layout", "", `{"layout":"grid"}`, "kaiki", def, "talismans", "follow"},
		{"style plain", `{"style":"plain"}`, "", "plain", fromDesktop, "stacks", "follow"},
		{"style kaiki", `{"style":"kaiki"}`, "", "kaiki", fromDesktop, "talismans", "follow"},
		{"style plain, layout talismans", `{"style":"plain"}`, `{"layout":"talismans"}`, "plain", fromDesktop, "talismans", "talismans"},
		{"style kaiki, layout stacks", `{"style":"kaiki"}`, `{"layout":"stacks"}`, "kaiki", fromDesktop, "stacks", "stacks"},
		{"a broken desktop.json", `{"style":`, `{"layout":"stacks"}`, "plain", fromNotify, "stacks", "stacks"},
		{"an unknown style", `{"style":"grid"}`, "", "kaiki", def, "talismans", "follow"},
		// The layout is read although the popup beside it is broken.
		{"a broken popup", "", `{"layout":"stacks","popup":7}`, "plain", fromNotify, "", ""},
		{"a broken notifications.json", `{"style":"plain"}`, `{"layout":`, "plain", fromDesktop, "", ""},
		{"a broken notifications.json alone", "", `{"layout":`, "kaiki", def, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, cfgDir := settingsDaemon(t)
			for file, content := range map[string]string{"desktop.json": tc.desktop, "notifications.json": tc.notify} {
				if content != "" {
					writeNotifySettingsFile(t, filepath.Join(cfgDir, file), content)
				}
			}
			source := func(name string) origin.Source {
				if name == def {
					return origin.Source{Layer: origin.Default}
				}
				return origin.Source{Layer: origin.User, File: filepath.Join(cfgDir, name)}
			}
			var desk desktop.Status
			mustCall(t, client, protocol.MethodDesktopStatus, nil, &desk)
			if desk.Values.Style != tc.style || desk.Sources["style"] != source(tc.styleFrom) {
				t.Errorf("style = %q from %+v, want %q from %q", desk.Values.Style, desk.Sources["style"], tc.style, tc.styleFrom)
			}
			if tc.layout == "" {
				return
			}
			var st notify.SettingsStatus
			mustCall(t, client, protocol.MethodNotifySettings, nil, &st)
			if st.Layout != tc.layout || st.Choice != tc.choice {
				t.Errorf("layout = %q (choice %q), want %q (%q)", st.Layout, st.Choice, tc.layout, tc.choice)
			}
		})
	}
}

// An open shell hears of both halves, whichever file changed and whoever
// changed it.
func TestStyleAndLayoutChangesReachTheShell(t *testing.T) {
	client, cfgDir := settingsDaemon(t)
	notes := subscribeOnOwnConn(t, cfgDir, protocol.TopicNotify)
	desk := subscribeOnOwnConn(t, cfgDir, protocol.TopicDesktop)
	popup := notify.DefaultSettings().Popup

	mustCall(t, client, protocol.MethodDesktopSet, map[string]any{"style": "plain"}, nil)
	nextNotifySettings(t, notes, notify.Settings{Layout: "stacks", History: true, Popup: popup})
	nextStyle(t, desk, "plain")

	writeNotifySettingsFile(t, filepath.Join(cfgDir, "desktop.json"), `{"style":"kaiki"}`)
	nextNotifySettings(t, notes, notify.Settings{Layout: "talismans", History: true, Popup: popup})
	nextStyle(t, desk, "kaiki")

	mustCall(t, client, protocol.MethodDesktopSet, map[string]any{"reset": []string{"style"}}, nil)
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"layout": "stacks"}, nil)
	nextStyle(t, desk, "plain")

	// Resetting the layout that decided the style resets both.
	mustCall(t, client, protocol.MethodNotifySettings, map[string]any{"reset": []string{"layout"}}, nil)
	nextStyle(t, desk, "kaiki")
	nextNotifySettings(t, notes, notify.Settings{Layout: "talismans", History: true, Popup: popup})
}

func TestRunCLINotifyLayoutFollowsTheStyle(t *testing.T) {
	path := notifySettingsFile(setupTestDaemonSocket(t))
	writeNotifySettingsFile(t, filepath.Join(filepath.Dir(path), "desktop.json"), `{"style":"plain"}`)
	for _, step := range []struct{ set, want string }{{"", "stacks"}, {"talismans", "talismans"}, {"follow", "stacks"}} {
		if step.set != "" {
			if _, errOut, code := runNotifyCLI(t, "layout", step.set); code != 0 {
				t.Fatalf("layout %s: code=%d err=%q", step.set, code, errOut)
			}
		}
		if out, errOut, code := runNotifyCLI(t, "layout"); code != 0 || out != step.want+"\n" {
			t.Errorf("layout after %q = %q (code %d, err %q), want %s", step.set, out, code, errOut, step.want)
		}
	}
}

func nextStyle(t *testing.T, sub *ipc.Subscription, want string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		ev, err := sub.Next(ctx)
		if err != nil {
			t.Fatalf("no desktop event with the style %s: %v", want, err)
		}
		var st desktop.Status
		if ev.Type == "updated" && json.Unmarshal(ev.Data, &st) == nil && st.Values.Style == want {
			return
		}
	}
}
