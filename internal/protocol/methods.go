package protocol

import (
	"encoding/json"
	"slices"
)

// Versioned JSON-RPC v1 method catalog for kaiki.sock.
const (
	MethodPing        = "v1/ping"
	MethodSubscribe   = "v1/subscribe"
	MethodUnsubscribe = "v1/unsubscribe"
	MethodEvent       = "v1/event"

	MethodThemeList         = "v1/theme.list"
	MethodThemeCurrent      = "v1/theme.current"
	MethodThemeSwitch       = "v1/theme.switch"
	MethodThemeWallpaper    = "v1/theme.wallpaper"
	MethodThemeSetWallpaper = "v1/theme.set_wallpaper"
	MethodThemeFontsList    = "v1/theme.fonts_list"
	MethodThemeFontsSet     = "v1/theme.fonts_set"
	MethodThemeFontsImport  = "v1/theme.fonts_import"
	MethodThemeFontsDelete  = "v1/theme.fonts_delete"
	MethodThemeFontApps     = "v1/theme.font_apps"
	MethodThemeFontAppsSet  = "v1/theme.font_apps_set"
	MethodThemeUIStatus     = "v1/theme.ui_status"
	MethodThemeUISet        = "v1/theme.ui_set"
	MethodThemeCursors      = "v1/theme.cursors"
	MethodThemeExport       = "v1/theme.export"
	MethodThemeImport       = "v1/theme.import"
	MethodThemeDelete       = "v1/theme.delete"

	MethodAnimStatus = "v1/anim.status"
	MethodAnimApply  = "v1/anim.apply"
	MethodAnimSet    = "v1/anim.set"

	MethodAssetsList   = "v1/assets.list"
	MethodAssetsImport = "v1/assets.import"

	MethodClipList   = "v1/clip.list"
	MethodClipThumb  = "v1/clip.thumb"
	MethodClipCopy   = "v1/clip.copy"
	MethodClipDelete = "v1/clip.delete"
	//nolint:gosec // G101: JSON-RPC method name, not a credential.
	MethodClipWipe     = "v1/clip.wipe"
	MethodKeybindsList = "v1/keybinds.list"

	MethodCalendarVaults   = "v1/calendar.vaults"
	MethodCalendarSetVault = "v1/calendar.set_vault"
	MethodCalendarSettings = "v1/calendar.settings"
	MethodCalendarDay      = "v1/calendar.day"
	MethodCalendarMonth    = "v1/calendar.month"
	MethodCalendarAdd      = "v1/calendar.add"
	MethodCalendarToggle   = "v1/calendar.toggle"
	MethodCalendarDelete   = "v1/calendar.delete"

	MethodPomodoroStatus = "v1/pomodoro.status"
	MethodPomodoroToggle = "v1/pomodoro.toggle"
	MethodPomodoroReset  = "v1/pomodoro.reset"
	MethodPomodoroSkip   = "v1/pomodoro.skip"
	MethodPomodoroPreset = "v1/pomodoro.preset"

	MethodOverlayStatus = "v1/overlay.status"
	MethodOverlaySet    = "v1/overlay.set"
	MethodOverlayToggle = "v1/overlay.toggle"

	// The built-in parts of KaikiDE with their state, and switching one.
	MethodFeaturesList = "v1/features.list"
	MethodFeaturesSet  = "v1/features.set"

	// MethodPacksChanged tells kaikid that a kaiki command changed installed
	// packs; it passes that on as an event on TopicPacks.
	MethodPacksChanged = "v1/packs.changed"
	// The installed packs, what switching or removing one would do, and doing
	// it: packs.run takes the hash of the plan that was shown.
	MethodPacksGet  = "v1/packs.get"
	MethodPacksPlan = "v1/packs.plan"
	MethodPacksRun  = "v1/packs.run"

	// Desktop settings that belong to no theme: idle timeouts and the OSD.
	MethodDesktopStatus = "v1/desktop.status"
	MethodDesktopSet    = "v1/desktop.set"

	MethodLangList = "v1/lang.list"
	MethodLangSet  = "v1/lang.set"

	// Notifications (ADR-0010): kaikid keeps the state, the shell draws it.
	MethodNotifyState    = "v1/notify.state"
	MethodNotifyBar      = "v1/notify.bar"
	MethodNotifyDismiss  = "v1/notify.dismiss"
	MethodNotifyClear    = "v1/notify.clear"
	MethodNotifyRelease  = "v1/notify.release"
	MethodNotifyInvoke   = "v1/notify.invoke"
	MethodNotifyReply    = "v1/notify.reply"
	MethodNotifyOpen     = "v1/notify.open"
	MethodNotifyDND      = "v1/notify.dnd"
	MethodNotifyHub      = "v1/notify.hub"
	MethodNotifyRule     = "v1/notify.rule"
	MethodNotifySound    = "v1/notify.sound"
	MethodNotifySystem   = "v1/notify.system"
	MethodNotifyTerminal = "v1/notify.terminal"
	MethodNotifyRepair   = "v1/notify.repair"
	MethodNotifySettings = "v1/notify.settings"

	// Event sounds: the switches, the theme lookup and a play request.
	MethodSoundStatus = "v1/sound.status"
	MethodSoundSet    = "v1/sound.set"
	MethodSoundPlay   = "v1/sound.play"

	// The files a user may edit, and opening one of them by its id.
	MethodConfigFiles = "v1/config.files"
	MethodConfigOpen  = "v1/config.open"

	// The apps hub: open windows by workspace (the tray is drawn by the shell).
	MethodAppsWindows = "v1/apps.windows"
	MethodAppsFocus   = "v1/apps.focus"
	MethodAppsClose   = "v1/apps.close"
	MethodAppsSwitch  = "v1/apps.workspace"

	// The eye launcher: the applications, starting one by its id, and where its
	// window came up.
	MethodLauncherList   = "v1/launcher.list"
	MethodLauncherLaunch = "v1/launcher.launch"
	MethodLauncherWindow = "v1/launcher.window"

	// Pack plugins: every plugin folder with its state, bar cells and settings,
	// and switching one or changing its settings.
	MethodPluginsList = "v1/plugins.list"
	MethodPluginsSet  = "v1/plugins.set"

	// A call to an IpcHandler of the shell, passed on as an event.
	MethodShellCall = "v1/shell.call"
)

// Topic identifies a streaming server event topic on kaiki.sock.
type Topic string

// Supported subscription topics on kaiki.sock (ADR-0002).
const (
	TopicTheme    Topic = "theme"
	TopicPomodoro Topic = "pomodoro"
	TopicCalendar Topic = "calendar"
	TopicAssets   Topic = "assets"
	TopicAnim     Topic = "anim"
	TopicOverlay  Topic = "overlay"
	TopicNotify   Topic = "notify"
	TopicSound    Topic = "sound"
	TopicDesktop  Topic = "desktop"
	// TopicPacks says the files of installed packs changed, binds among them.
	TopicPacks Topic = "packs"
	// TopicFeatures says a built-in part was switched on or off.
	TopicFeatures Topic = "features"
	// TopicShell carries calls to the shell; only the shell itself listens to it.
	TopicShell Topic = "shell"
)

// Topics lists every topic of the v1 protocol; events.schema.json names the same.
func Topics() []Topic {
	return []Topic{
		TopicTheme, TopicPomodoro, TopicCalendar, TopicAssets, TopicAnim, TopicOverlay,
		TopicNotify, TopicSound, TopicDesktop, TopicPacks, TopicFeatures, TopicShell,
	}
}

// ValidTopic reports whether a topic is part of the v1 protocol.
func ValidTopic(t Topic) bool { return slices.Contains(Topics(), t) }

// PingResult describes the `v1/ping` reply containing daemon and protocol versions.
type PingResult struct {
	Version         string `json:"version"`
	ProtocolVersion string `json:"protocol_version"`
	UptimeSec       int64  `json:"uptime_sec"`
}

// SubscribeParams supplies topics for `v1/subscribe` or `v1/unsubscribe`.
type SubscribeParams struct {
	Topics []Topic `json:"topics"`
}

// SubscribeResult returns the sorted active subscriptions for the connection.
type SubscribeResult struct {
	Topics []Topic `json:"topics"`
}

// EventTypeResync tells a subscriber that events of the topic were dropped
// because it read too slowly. It carries no data: the subscriber reads the
// topic's state again. Any topic can send it.
const EventTypeResync = "resync"

// Event describes the payload of a `v1/event` server push notification.
type Event struct {
	Topic     Topic           `json:"topic"`
	Type      string          `json:"type"`
	Timestamp string          `json:"timestamp"`
	Data      json.RawMessage `json:"data,omitempty"`
}

// WaybarPayload describes the standard JSON frame for streaming Waybar custom modules.
type WaybarPayload struct {
	Text       string `json:"text"`
	Alt        string `json:"alt,omitempty"`
	Tooltip    string `json:"tooltip,omitempty"`
	Class      string `json:"class,omitempty"`
	Percentage int    `json:"percentage,omitempty"`
}
