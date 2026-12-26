package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/watch"
	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

const (
	// notifySettingsDebounce batches the events of one atomic write.
	notifySettingsDebounce = 250 * time.Millisecond
	// notifyWatchRetry is how soon a failed watch on the config dir is tried again.
	notifyWatchRetry = 5 * time.Second
	notifyRulesUsage = "Usage: kaiki notify [--dry-run] rule <app> <mute|unmute|popup on|off|sound <name|/path|silent|none>|reset>"
)

// notifyRuleChange is one edit to an app's rule; nil fields stay as they are.
type notifyRuleChange struct {
	App   string  `json:"app"`
	Mute  *bool   `json:"mute"`
	Popup *bool   `json:"popup"`
	Sound *string `json:"sound"`
	Reset bool    `json:"reset"`
}

func rulesOf(settings map[string]json.RawMessage) (notify.Rules, error) {
	return notify.ParseRules(settings["rules"])
}

// loadNotifyRules reads the rules from notifications.json.
func loadNotifyRules() (notify.Rules, error) {
	settings, err := readNotifySettings(notifySettingsPath())
	if err != nil {
		return nil, err
	}
	return rulesOf(settings)
}

// editNotifyRule applies one change and writes the file back with every
// other key kept. A rule back at the defaults is dropped, so the file holds
// only what the user changed.
func editNotifyRule(ch notifyRuleChange, dryRun bool) (notify.Rules, error) {
	app := notify.RuleKey(ch.App)
	if app == "" {
		return nil, fmt.Errorf("%w: no app", notify.ErrBadRule)
	}
	if ch.Sound != nil {
		if err := notify.CheckSound(*ch.Sound); err != nil {
			return nil, err
		}
	}
	path := notifySettingsPath()
	unlock, err := lockNotifySettings(path, !dryRun)
	if err != nil {
		return nil, err
	}
	defer unlock()
	settings, err := readNotifySettings(path)
	if err != nil {
		return nil, err
	}
	rules, err := rulesOf(settings)
	if err != nil {
		return nil, err
	}
	old, exists := rules[app]
	if r := ch.apply(old, exists); r == notify.DefaultRule() {
		delete(rules, app)
	} else {
		rules[app] = r
	}
	if dryRun {
		return rules, nil
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	settings["rules"] = raw
	return rules, writeNotifySettings(path, settings)
}

// apply returns the rule with the change made; a new rule or a reset starts
// from the defaults.
func (ch notifyRuleChange) apply(r notify.Rule, exists bool) notify.Rule {
	if !exists || ch.Reset {
		r = notify.DefaultRule()
	}
	if ch.Mute != nil {
		r.Mute = *ch.Mute
	}
	if ch.Popup != nil {
		r.Popup = *ch.Popup
	}
	if ch.Sound != nil {
		r.Sound = *ch.Sound
	}
	return r
}

// parseRuleArgs maps `rule <app> <what> [value]` to a change.
func parseRuleArgs(args []string) (notifyRuleChange, bool) {
	if len(args) < 2 {
		return notifyRuleChange{}, false
	}
	ch := notifyRuleChange{App: args[0]}
	what, rest := args[1], args[2:]
	if len(rest) == 0 {
		return ch, ch.setFlag(what)
	}
	if len(rest) != 1 {
		return ch, false
	}
	switch what {
	case "popup":
		if rest[0] != "on" && rest[0] != "off" {
			return ch, false
		}
		v := rest[0] == "on"
		ch.Popup = &v
		return ch, true
	case "sound":
		s := rest[0]
		if s == "none" {
			s = ""
		}
		ch.Sound = &s
		return ch, notify.ValidSound(s)
	default:
		return ch, false
	}
}

// setFlag handles the verbs without a value.
func (ch *notifyRuleChange) setFlag(what string) bool {
	on, off := true, false
	switch what {
	case "mute":
		ch.Mute = &on
	case "unmute":
		ch.Mute = &off
	case "reset":
		ch.Reset = true
	default:
		return false
	}
	return true
}

func runNotifyRule(args []string, dryRun bool, stdout, stderr io.Writer) int {
	ch, ok := parseRuleArgs(args)
	if !ok {
		_, _ = fmt.Fprintln(stderr, notifyRulesUsage)
		return 2
	}
	rules, err := editNotifyRule(ch, dryRun)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return 1
	}
	app := notify.RuleKey(ch.App)
	desc := "default"
	if r, ok := rules[app]; ok {
		desc = describeRule(r)
	}
	if dryRun {
		_, _ = fmt.Fprintf(stdout, "would set %s to %s in %s\n", app, desc, notifySettingsPath())
		return 0
	}
	_, _ = fmt.Fprintf(stdout, "%s: %s\n", app, desc)
	return 0
}

func runNotifyRules(stdout, stderr io.Writer) int {
	rules, err := loadNotifyRules()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki notify: %v\n", err)
		return 1
	}
	apps := make([]string, 0, len(rules))
	width := 0
	for app := range rules {
		apps = append(apps, app)
		width = max(width, len(app))
	}
	slices.Sort(apps)
	for _, app := range apps {
		_, _ = fmt.Fprintf(stdout, "%-*s  %s\n", width, app, describeRule(rules[app]))
	}
	return 0
}

func describeRule(r notify.Rule) string {
	var parts []string
	if r.Mute {
		parts = append(parts, "mute")
	}
	if !r.Popup {
		parts = append(parts, "no popup")
	}
	if r.Sound != "" {
		parts = append(parts, "sound "+r.Sound)
	}
	if len(parts) == 0 {
		return "default"
	}
	return strings.Join(parts, ", ")
}

// reloadNotifyRules hands the file's rules to the service; a broken file is
// reported and the rules in force stay.
func (d *daemonRuntime) reloadNotifyRules() {
	rules, err := loadNotifyRules()
	if err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: notification rules: %v; keeping the previous ones\n", err)
		return
	}
	d.notifySvc.SetRules(rules)
}

// syncPluginBar keeps the Waybar file of the plugin buttons in place: written
// when kaikid starts, so the include in the bar config finds it on a machine
// that has never run a deploy with plugins, and again when plugins.json is
// edited by hand.
func (d *daemonRuntime) syncPluginBar() {
	if err := syncPluginBar(); err != nil {
		_, _ = fmt.Fprintf(d.stderr, "kaikid: plugins: %v\n", err)
	}
}

// runSettingsWatcher follows the settings files kaikid reads from the config
// directory, so an edit by hand or by the command line applies at once:
// notifications.json (rules, history), the style in desktop.json and the
// sound settings.
func (d *daemonRuntime) runSettingsWatcher(ctx context.Context) {
	notifyPath := notifySettingsPath()
	dir := filepath.Dir(notifyPath)
	made := false
	for ctx.Err() == nil {
		// Made once only: a directory that goes away later was moved or
		// deleted by the user, who may be putting another in its place.
		if !made {
			made = os.MkdirAll(dir, 0o700) == nil
		}
		if made {
			if w, err := watch.New([]string{dir}, notifySettingsDebounce); err == nil {
				// The socket opens before the watch is in place, so an edit
				// made in between (a client that starts with kaikid, or a
				// retry after the directory vanished) would wait for the next
				// one: read the files once now that changes are followed.
				d.reloadNotifyRules()
				d.publishNotifySettings()
				d.reloadSoundSettings()
				d.syncPluginBar()
				d.applyFeatures()
				_ = w.Run(ctx, func(changed string) {
					_, op := trace.Start(ctx, "job", "settings-reload")
					d.settingsFileChanged(changed)
					op.End(nil)
				})
				_ = w.Close()
			}
		}
		select {
		case <-ctx.Done():
		case <-time.After(notifyWatchRetry):
		}
	}
}

func (d *daemonRuntime) settingsFileChanged(path string) {
	notifyPath := notifySettingsPath()
	switch filepath.Clean(path) {
	case featureStore().Path:
		d.applyFeatures()
	case pluginStore().Settings:
		if err := syncPlugins(context.Background()); err != nil {
			_, _ = fmt.Fprintf(d.stderr, "kaikid: plugins: %v\n", err)
		}
		d.publishPacksChanged(context.Background())
	case filepath.Join(filepath.Dir(notifyPath), "desktop.json"):
		// Only the style: the other settings are read when used.
		d.announceStyle()
		d.publishNotifySettings()
	case notifyPath:
		d.reloadNotifyRules()
		d.publishNotifySettings()
		d.announceStyle()
		// "history": false deletes the file at once.
		d.requestNotifySave()
	case soundConfigPath(), soundLocalPath():
		d.reloadSoundSettings()
	}
}
