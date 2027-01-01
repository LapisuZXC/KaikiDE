package feature

// Registry lists every built-in part with the slots it fills. The settings
// hub shows the sections in this order, and shell/PartsCatalog.qml is written
// from it (make shell-parts).
func Registry() []Part {
	return []Part{
		themesPart(),
		desktopPart(),
		notificationsPart(),
		soundsPart(),
		calendarPart(),
		clipboardPart(),
		appsHubPart(),
		keybindsPart(),
		settingsPart(),
	}
}

func themesPart() Part {
	return Part{
		ID: "themes", Fixed: true, Title: "Themes",
		Panels: []Panel{{Name: "theme", Title: "Theme Selector", Width: 480, Height: 440, Source: "ThemePanel.qml"}},
		Sections: []Section{
			{ID: "wallpapers", Title: "Wallpapers", Source: "WallpapersTab.qml", Terminal: []string{"kaiki theme wallpaper [next|prev]"}},
			{ID: "animations", Title: "Animations", Source: "AnimationsTab.qml", Terminal: []string{
				"kaiki anim status",
				"kaiki anim set [--engine=...] [--style=...] [--intensity=...] [--speed=...] [--drag=true|false] [--blur=true|false]",
			}},
			{ID: "clock", Title: "Clock & Overlay", Source: "ClockTab.qml", Terminal: []string{
				"kaiki overlay status",
				"kaiki overlay clock [--enabled=true|false] [--style=...] [--position=...] [--size=S|M|L]",
			}},
			{ID: "fonts", Title: "Fonts", Source: "FontsTab.qml", Terminal: []string{
				"kaiki theme fonts list",
				"kaiki theme fonts set [--ui=<family>] [--mono=<family>] [--cjk=<family>] [--size=<n>] [--reset]",
				"kaiki theme fonts import <font-file>...",
				"kaiki theme fonts delete <filename>",
				"kaiki config edit targets.json  (font_apps and builtin: fonts in other apps)",
			}},
		},
	}
}

func desktopPart() Part {
	return Part{
		ID: "desktop", Fixed: true, Title: "Desktop",
		Sections: []Section{
			{ID: "desktop", Title: "Desktop", Source: "DesktopTab.qml", Terminal: []string{
				"kaiki theme ui status",
				"kaiki theme ui set [--radius=<n>] [--border-width=<n>] [--glow=<0-1>] [--cursor=<name>] [--cursor-size=<n>]",
				"kaiki theme ui reset [field...]",
				"kaiki desktop status",
				"kaiki desktop set [--style=kaiki|plain] [--launcher=rofi|eyes] [--idle-lock=<sec|off>] [--idle-dpms=<sec|off>] [--idle-suspend=<sec|off>] [--osd-volume-step=<n>] [--osd-brightness-step=<n>] [--osd-timeout=<ms>] [--osd-show=on|off]",
				"kaiki desktop reset [field...]",
			}},
		},
	}
}

func notificationsPart() Part {
	return Part{
		ID:       Notifications,
		Title:    "Notifications",
		Summary:  "What programs tell you: popups, the hub with its history, Do Not Disturb",
		Off:      "the popups, the hub, its keybind and the bell on the bar; another notification daemon can take over",
		Stays:    "the history, the rules and the settings; KaikiDE's own messages go to the daemon that takes over",
		Commands: []string{"notify"},
		BarCells: []string{"notify"},
		Methods:  []string{"v1/notify."},
		Sections: []Section{
			{ID: "notifications", Title: "Notifications", Source: "NotificationsTab.qml", Terminal: []string{
				"kaiki notify settings [--layout=follow|talismans|stacks] [--history=true|false] [--popup-low=<ms>] [--popup-normal=<ms>] [--popup-max=<n>] [--reset]",
				"kaiki theme ui set [--layout=glass|ledger|shrine]  (the card shape of the stacks layout, per theme)",
				"kaiki theme ui reset layout",
				"kaiki notify dnd [on|off|toggle]",
				"kaiki notify rules",
				"kaiki notify rule <app> <mute|unmute|popup on|off|sound <name>|reset>",
			}},
		},
	}
}

func soundsPart() Part {
	return Part{
		ID: "sounds", Fixed: true, Title: "Sounds",
		Sections: []Section{
			{ID: "sounds", Title: "Sounds", Source: "SoundsTab.qml", Terminal: []string{
				"kaiki sound status",
				"kaiki sound on|off",
				"kaiki sound volume <0-100>",
				"kaiki sound theme <name>",
				"kaiki sound event <id> on|off",
				"kaiki sound play --preview <event>",
			}},
		},
	}
}

func calendarPart() Part {
	return Part{
		ID:       Calendar,
		Title:    "Calendar & Pomodoro",
		Summary:  "Daily notes, tasks, reminders and the focus timer",
		Off:      "the panel, its keybinds, the bar timer, reminders and the notes folder watcher; a running timer is paused",
		Stays:    "your notes and the calendar settings",
		Commands: []string{"calendar", "pomodoro"},
		Panels:   []Panel{{Name: "calendar", Title: "Calendar & Pomodoro", Width: 840, Height: 520, Source: "CalendarPanel.qml"}},
		TUI:      []string{"calendar", "pomodoro"},
		Sections: []Section{
			{ID: "calendar", Title: "Calendar", Source: "CalendarTab.qml", Terminal: []string{
				"kaiki calendar vaults",
				"kaiki calendar set-vault <name>",
				"kaiki calendar settings [--dry-run] [--reminder-lead=<0-120|default>]",
				"kaiki pomodoro preset [--keep-timer] <focus-min> <break-min>",
			}},
		},
		BarCells: []string{"pomodoro"},
		Methods:  []string{"v1/calendar.", "v1/pomodoro."},
	}
}

func clipboardPart() Part {
	return Part{
		ID:       Clipboard,
		Title:    "Clipboard history",
		Summary:  "What you copied, text and pictures, to paste again",
		Off:      "the recording, the panel, its keybind and the clipboard menu",
		Stays:    "the history recorded so far; cliphist wipe deletes it",
		Commands: []string{"menu clip"},
		Panels:   []Panel{{Name: "clip", Title: "Clipboard History", Width: 680, Height: 460, Source: "ClipPanel.qml"}},
		TUI:      []string{"clip"},
		Methods:  []string{"v1/clip."},
		Autostart: Autostart{
			Program: "wl-paste", Words: []string{"cliphist", "store"},
			Commands: []string{"wl-paste --type text --watch cliphist store", "wl-paste --type image --watch cliphist store"},
		},
	}
}

func appsHubPart() Part {
	return Part{
		ID:       AppsHub,
		Title:    "Apps hub",
		Summary:  "Background apps and open windows, in place of a tray",
		Off:      "the hub, its keybind and its button on the bar; tray icons then have no place to show",
		Stays:    "the apps themselves, those that run in the background too",
		Overlays: []string{"apps"},
		BarCells: []string{"apps"},
		Methods:  []string{"v1/apps."},
	}
}

func keybindsPart() Part {
	return Part{
		ID: "keybinds", Fixed: true, Title: "Keybind board",
		Panels: []Panel{{Name: "keybinds", Title: "Keybind Reference", Mark: "早見表", Width: 1040, Height: 736, Source: "KeybindsPanel.qml"}},
	}
}

func settingsPart() Part {
	return Part{
		ID: "settings", Fixed: true, Title: "Settings hub",
		Panels: []Panel{{Name: "settings", Title: "Settings", Mark: "設定", Width: 900, Height: 620, Source: "SettingsHub.qml"}},
		Sections: []Section{
			{ID: "files", Title: "Files", Source: "FilesTab.qml", Terminal: []string{
				"kaiki config files",
				"kaiki config edit <id>",
				"kaiki config explain [domain[.field]]",
			}},
			{ID: "parts", Title: "Parts", Source: "PartsTab.qml", Terminal: []string{
				"kaiki feature list",
				"kaiki feature on|off [--dry-run] <part>",
				"kaiki pack list",
				"kaiki pack enable|disable [--dry-run] <name>",
				"kaiki pack remove [--dry-run] <name>",
			}},
		},
	}
}
