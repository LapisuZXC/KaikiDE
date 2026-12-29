package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/google/renameio/v2"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

// notifySaveDelay batches a burst of changes (a clear, a download's progress)
// into one write.
const notifySaveDelay = time.Second

// notifyHistoryPath is where the history outlives kaikid.
func notifyHistoryPath() string {
	return filepath.Join(kaikiDirs().State, "notifications.json")
}

// notifyHistoryEnabled reads "history" from notifications.json each time, so
// turning it off takes effect without a restart. Only an explicit false turns
// it off: a missing or broken settings file keeps the default.
func notifyHistoryEnabled() bool {
	settings, err := readNotifySettings(notifySettingsPath())
	if err != nil {
		return true
	}
	var on bool
	if json.Unmarshal(settings["history"], &on) == nil {
		return on
	}
	return true
}

// notifyHistoryAside is where a history file kaikid cannot read is kept.
func notifyHistoryAside(path string) string { return path + ".broken" }

// loadNotifyHistory restores the last session. A file it cannot read is moved
// aside, never overwritten, so nothing is lost to a format kaikid does not know.
func (d *daemonRuntime) loadNotifyHistory(store *notify.Store) {
	path := notifyHistoryPath()
	if !notifyHistoryEnabled() {
		d.removeNotifyHistory(path)
		return
	}
	defer d.expireNotifyHistoryAside(path)
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: notification history: %v\n", err)
		return
	}
	ns, err := notify.DecodeHistory(raw, time.Now())
	if err != nil {
		aside := notifyHistoryAside(path)
		_, _ = fmt.Fprintf(d.stderr, "kaikid: notification history: %v; kept as %s\n", err, aside)
		_ = os.Rename(path, aside)
		return
	}
	store.Restore(ns)
}

// removeNotifyHistory deletes the history and the copy set aside: both hold
// other people's messages.
func (d *daemonRuntime) removeNotifyHistory(path string) {
	d.removeNotifyFile(path)
	d.removeNotifyFile(notifyHistoryAside(path))
}

// expireNotifyHistoryAside deletes the copy set aside once everything in it is
// past the age limit. Its text cannot be read, but no message in it is newer
// than its last write, and moving it aside kept that time.
func (d *daemonRuntime) expireNotifyHistoryAside(path string) {
	aside := notifyHistoryAside(path)
	if info, err := os.Stat(aside); err == nil && time.Since(info.ModTime()) > notify.HistoryMaxAge {
		d.removeNotifyFile(aside)
	}
}

func (d *daemonRuntime) removeNotifyFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: notification history: %v\n", err)
	}
}

// requestNotifySave asks runNotifyHistory for a write; a pending request
// already covers this change.
func (d *daemonRuntime) requestNotifySave() {
	select {
	case d.notifySaveCh <- struct{}{}:
	default:
	}
}

// runNotifyHistory writes the history a moment after it changes. The last
// write is serveDaemon's, once nothing can change the history any more.
func (d *daemonRuntime) runNotifyHistory(ctx context.Context) {
	pending := false
	timer := time.NewTimer(notifySaveDelay)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-d.notifySaveCh:
			if !pending {
				pending = true
				timer.Reset(notifySaveDelay)
			}
		case <-timer.C:
			pending = false
			_, op := trace.Start(ctx, "job", "save-notifications")
			d.saveNotifyHistory()
			op.End(nil)
		}
	}
}

func (d *daemonRuntime) saveNotifyHistory() {
	path := notifyHistoryPath()
	if !notifyHistoryEnabled() {
		d.removeNotifyHistory(path)
		return
	}
	d.expireNotifyHistoryAside(path)
	raw, err := notify.EncodeHistory(d.notifySvc.State().History, time.Now())
	if err == nil {
		err = os.MkdirAll(filepath.Dir(path), 0o700)
	}
	if err == nil {
		// 0600: the history is other people's messages.
		err = renameio.WriteFile(path, raw, 0o600)
	}
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: notification history: %v\n", err)
	}
}
