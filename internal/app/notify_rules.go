package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/notify"
	"github.com/LapisuZXC/KaikiDE/internal/platform/watch"
)

const (
	// notifySettingsDebounce batches the events of one atomic write.
	notifySettingsDebounce = 250 * time.Millisecond
	// notifyWatchRetry is how soon a failed watch on the config dir is tried again.
	notifyWatchRetry = 5 * time.Second
	notifyRulesUsage = "Usage: kaiki notify [--dry-run] rule <app> <mute|unmute|popup on|off|sound <name|/path|none>|reset>"
	// notifySoundTimeout stops a sound that will not end (a long file, a
	// stuck player).
	notifySoundTimeout = 15 * time.Second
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

// runNotifySettingsWatcher follows notifications.json, so a rule written by
// hand or by `kaiki notify rule` applies at once.
func (d *daemonRuntime) runNotifySettingsWatcher(ctx context.Context) {
	path := notifySettingsPath()
	dir := filepath.Dir(path)
	for ctx.Err() == nil {
		if err := os.MkdirAll(dir, 0o700); err == nil {
			if w, err := watch.New([]string{dir}, notifySettingsDebounce); err == nil {
				_ = w.Run(ctx, func(changed string) {
					if filepath.Clean(changed) == path {
						d.reloadNotifyRules()
						// "history": false deletes the file at once.
						d.requestNotifySave()
					}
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

// soundPlayer plays rule sounds with PipeWire's pw-play, or paplay.
type soundPlayer struct {
	stderr io.Writer
}

var errNoSoundPlayer = errors.New("neither pw-play nor paplay is installed")

func (p soundPlayer) Play(sound string) {
	file := resolveSound(sound)
	if file == "" {
		_, _ = fmt.Fprintf(p.stderr, "kaikid: notification sound %q not found\n", sound)
		return
	}
	player := ""
	for _, name := range []string{"pw-play", "paplay"} {
		if path, err := exec.LookPath(name); err == nil {
			player = path
			break
		}
	}
	if player == "" {
		_, _ = fmt.Fprintf(p.stderr, "kaikid: notification sound: %v\n", errNoSoundPlayer)
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), notifySoundTimeout)
		defer cancel()
		_ = exec.CommandContext(ctx, player, file).Run() //nolint:gosec // fixed player; file is a resolved sound path
	}()
}

// resolveSound finds a sound: an absolute path as it is, or a name in the
// freedesktop sound theme under the XDG data dirs.
func resolveSound(sound string) string {
	if filepath.IsAbs(sound) {
		if _, err := os.Stat(sound); err == nil {
			return sound
		}
		return ""
	}
	if !notify.ValidSound(sound) || sound == "" {
		return ""
	}
	// Data is $XDG_DATA_HOME/kaiki; sounds live beside it.
	dirs := []string{filepath.Dir(kaikiDirs().Data)}
	dataDirs := os.Getenv("XDG_DATA_DIRS")
	if dataDirs == "" {
		dataDirs = "/usr/local/share:/usr/share"
	}
	dirs = append(dirs, filepath.SplitList(dataDirs)...)
	for _, dir := range dirs {
		for _, ext := range []string{".oga", ".ogg", ".wav"} {
			f := filepath.Join(dir, "sounds", "freedesktop", "stereo", sound+ext)
			// G703: the name matched ValidSound's pattern, so it holds no separator.
			if _, err := os.Stat(f); err == nil { //nolint:gosec // see above
				return f
			}
		}
	}
	return ""
}
