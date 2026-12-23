package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// registerNotifySettingsHandlers serves the settings hub's Notifications
// section: without params the call reads the settings, with a patch it
// changes the fields the patch names.
func (d *daemonRuntime) registerNotifySettingsHandlers() {
	d.srv.Handle(protocol.MethodNotifySettings, func(_ context.Context, raw json.RawMessage) (any, *protocol.RPCError) {
		var patch notify.SettingsPatch
		if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
			if err := json.Unmarshal(trimmed, &patch); err != nil {
				return nil, invalidParams(err.Error())
			}
		}
		d.notifyFileMu.Lock()
		st, changed, err := editNotifySettings(patch, false)
		d.notifyFileMu.Unlock()
		if err != nil {
			return nil, mapNotifySettingsError(err)
		}
		status := notify.StatusOf(st)
		if changed {
			// The watcher would tell the shell too, a debounce later.
			d.publishEvent(protocol.TopicNotify, "settings", status)
			// "history": false deletes the file at once.
			d.requestNotifySave()
		}
		return status, nil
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
	d.publishEvent(protocol.TopicNotify, "settings", notify.StatusOf(st))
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
	}
	return f.DND
}

// saveNotifyDND writes Do Not Disturb when it changed. The service reports
// one change at a time, so the writes land in order.
func (d *daemonRuntime) saveNotifyDND(on bool) {
	if d.notifyDNDLast.Swap(on) == on {
		return
	}
	raw, _ := json.Marshal(notifyDNDFile{DND: on})
	if err := writeConfigFile(notifyDNDPath(), append(raw, '\n')); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: Do Not Disturb state: %v\n", err)
	}
}
