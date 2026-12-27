package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// registerNotifySettingsHandlers serves the settings hub's Notifications
// section: without params the call reads the settings, with a patch it
// changes the fields the patch names.
func (d *daemonRuntime) registerNotifySettingsHandlers() {
	d.srv.Handle(protocol.MethodNotifySettings, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var patch notify.SettingsPatch
		if rpcErr := decodeOptionalParams(raw, &patch); rpcErr != nil {
			return nil, rpcErr
		}
		st, changed, err := editNotifySettings(patch, false)
		if err != nil {
			return nil, mapNotifySettingsError(err)
		}
		if changed {
			// The watcher would tell the shell too, a debounce later.
			d.announceNotifySettings(st)
			d.announceStyle()
			// "history": false deletes the file at once.
			d.requestNotifySave()
		}
		return notifySettingsStatus(st), nil
	})
}

// publishNotifySettings tells the shell what notifications.json now says,
// after an edit by hand or by the command line. A "popup" kaikid cannot
// follow is reported and the shell keeps what it had.
func (d *daemonRuntime) publishNotifySettings() {
	keys, err := readNotifySettings(notifySettingsPath())
	if err != nil {
		// reloadNotifyRules, which runs beside this, has reported the file.
		return
	}
	st, err := notify.ParseSettings(keys)
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: notification settings: %v; keeping the previous ones\n", err)
		return
	}
	d.announceNotifySettings(st.Following(followedLayout()))
}

// announceNotifySettings publishes the settings unless the shell was told
// the same last: the watcher sees kaikid's own writes too, and every write
// of a rule. The lock keeps the events in the order of the comparisons, so
// the last event is the last value compared.
func (d *daemonRuntime) announceNotifySettings(st notify.Settings) {
	d.notifySettingsMu.Lock()
	defer d.notifySettingsMu.Unlock()
	if st == d.notifySettingsSent {
		return
	}
	d.notifySettingsSent = st
	d.publishEvent(protocol.TopicNotify, "settings", notifySettingsStatus(st))
}

// holdPopups reports whether popups wait in the hub: a fullscreen window is in
// view and the user has not asked for popups over it. Hyprland is asked each
// time rather than followed, so the answer cannot go stale. When it does not
// answer, a popup too many is better than a notification nobody saw.
func (d *daemonRuntime) holdPopups(hypr *hypripc.Client) bool {
	d.notifySettingsMu.Lock()
	over := d.notifySettingsSent.Popup.Fullscreen
	d.notifySettingsMu.Unlock()
	if over || hypr == nil {
		return false
	}
	full, err := hypr.FullscreenInView(context.Background())
	return err == nil && full
}

// notifyDNDPath holds Do Not Disturb between kaikid's runs. It is state, not
// a setting: nobody edits it, and a pack never carries it.
func notifyDNDPath() string {
	return filepath.Join(kaikiDirs().State, "dnd.json")
}

type notifyDNDFile struct {
	DND bool `json:"dnd"`
}

// loadNotifyDND restores Do Not Disturb, so a kaikid restart (an update, a
// crash) does not start ringing in the middle of a call. A file kaikid cannot
// read means off; the next change replaces it.
func (d *daemonRuntime) loadNotifyDND() bool {
	raw, err := os.ReadFile(filepath.Clean(notifyDNDPath()))
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	var f notifyDNDFile
	if err == nil {
		err = json.Unmarshal(raw, &f)
	}
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: Do Not Disturb state: %v\n", err)
		return false
	}
	return f.DND
}

// saveNotifyDND writes Do Not Disturb when it differs from the file. The
// service reports one change at a time, so the writes land in order. A write
// that failed is tried again with the next change.
func (d *daemonRuntime) saveNotifyDND(on bool) {
	if d.notifyDNDLast.Load() == on {
		return
	}
	raw, _ := json.Marshal(notifyDNDFile{DND: on})
	if err := writeConfigFile(notifyDNDPath(), append(raw, '\n')); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: Do Not Disturb state: %v\n", err)
		return
	}
	d.notifyDNDLast.Store(on)
}
