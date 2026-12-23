# Changelog

All notable changes are recorded here. `0.1.0` is the first tagged release; the pre-release history below covers development before it.

## Unreleased

### Editor
- Neovim is KaikiDE's editor (ADR-0011). `neovim` is now a required package, and `kaiki deploy apply` writes `~/.config/environment.d/50-kaiki-editor.conf` with `EDITOR=nvim` and `VISUAL=nvim`, in effect from the next login. The file is yours once you delete its first line: a file without that line is never overwritten or removed, and it is not written at all when another file in `environment.d` already sets `EDITOR` or `VISUAL`. `kaiki deploy rollback` removes the generated one. To use another editor, set both variables in a later file such as `environment.d/60-editor.conf`.
- `kaiki deploy apply --with-shell`: the `~/.bashrc` block exports `EDITOR` and `VISUAL` as `nvim` when neither is set.
- Fix: with no `$EDITOR` set, the hub's Files section and `kaiki config edit` open a file in Neovim, not with `xdg-open`, which could open a `.conf` file in an office suite. `xdg-open` is used only when no editor or no kitty is installed.
- `kaiki config files` lists `environment.d/50-kaiki-editor.conf` in a new Editor group.

### Shell
- Settings has a Notifications section (`kaiki ui settings notifications`, or the new gear in the notification hub's header): the hub's layout, whether the history is kept on disk, how long a low and a normal popup stay, how many popups show at once (each a number stepped with `←` `→`, `R` for its default), a Do Not Disturb switch and a link to the per-app rules. The popup numbers are new settings, `"popup": {"low_ms", "normal_ms", "max"}` in `~/.config/kaiki/notifications.json` (4 s, 7 s and 4 as before); `kaiki notify settings [--popup-low=<ms>] [--popup-normal=<ms>] [--popup-max=<n>] [--layout=…] [--history=true|false] [--reset]` prints or changes the same fields. See `docs/notifications.md`.
- Do Not Disturb survives a kaikid restart and a reboot: it stays on until you turn it off.
- Notifications: the per-app rule sound `silent` (`kaiki notify rule telegram sound silent`, or the Rules tab) plays nothing, so an app that rings on its own, such as Telegram, no longer rings twice.
- The configuration hub is now Settings: `kaiki ui settings [section]` opens it, on a named section (`wallpapers`, `animations`, `clock`, `fonts`) or on the one last used. The sections are a column on the left instead of a tab row, in a slightly larger window (900×540), which leaves room for the sections to come. `kaiki ui wallpaper` still works, so existing keybinds and Waybar configs need no change; the default `SUPER + SHIFT + W` bind and the bar's right click now run `kaiki ui settings`. See `docs/settings-hub.md`.
- Settings has a Sounds section (`kaiki ui settings sounds`): the master switch, the volume, the installed sound themes, and every event with its own switch. `P` plays the focused event's sound, also while it is switched off, and `R` puts the focused setting back to its default. A sound file of your own is shown beside its event, marked "machine-local" when it lives in `local.json`; the hub never changes those files. `kaiki sound play --preview <event>` does the same from the command line, and `kaiki sound --json status` now lists the installed themes. See `docs/sound.md`.
- Settings has a Calendar section (`kaiki ui settings calendar`, or `S` in the calendar panel): where the notes live (`Local` or an Obsidian vault, picking one is still the consent), how long before an event its reminder comes, and the pomodoro focus and break lengths. The reminder lead is the new `reminder_lead_min` in `~/.config/kaiki/calendar.json` (0–120 minutes, 10 by default, `0` leaves only the reminder at the start), also set with `kaiki calendar settings --reminder-lead=<min>`. A `reminder_lead_min` the file gets wrong is reported and the 10-minute default applies; the file is left for you to repair. Changing a pomodoro length there no longer stops a running timer (`kaiki pomodoro preset --keep-timer`). See `docs/calendar.md`.
- `kaiki ui --mode=fast settings`, and `kaiki ui settings` without the Quickshell shell, print the commands that change the same settings instead of opening the TUI's theme tab; from a keybind the reason arrives as a desktop notification.
- The shell's IPC has `toggleSection`: `qs ipc call kaiki toggleSection settings <section>` opens the hub on a section, switches to it, or closes the hub when it already shows. `toggle` and `open` are unchanged, and the hub's old panel name still works: `toggle wallpaper` and `open wallpaper` open the hub on Wallpapers.

- Settings has a Desktop section (`kaiki ui settings desktop`): the active theme's corner radius, border width, glow, card layout, cursor theme and cursor size, each changed and reset (`R`) from the keyboard. The changes are saved per theme in the new `~/.config/kaiki/ui.json`, reach Hyprland, hyprlock, rofi, GTK and the panels at once, and are still there after switching to another theme and back. `kaiki theme ui status|set|reset` does the same from a terminal, and `v1/theme.ui_status` / `v1/theme.ui_set` over `kaiki.sock`. A `ui.json` with a typo is reported and left alone. Config packs carry the file as `wm/ui.json`. `kaiki config explain ui` says which of these values are the theme's and which are yours, and `kaiki config files` lists `ui.json`. See `docs/theme.md`.
- The Desktop section of Settings and the new `kaiki desktop status|set|reset` set when the idle session locks, the screens switch off and the machine suspends (or never), how far a volume or brightness key press moves the level, and how long the on-screen display stays. They are saved in `~/.config/kaiki/desktop.json` and travel in packs as `wm/desktop.json`. The idle times are written to `hypridle.conf`, and `kaiki deploy apply` no longer puts the shipped times back; a `hypridle.conf` you wrote yourself is left alone and shown read-only with an Open button, which opens it in your editor. `kaiki config explain desktop` and `kaiki config files` cover `desktop.json`. A generated `hypridle.conf` you had edited by hand is kept as `hypridle.conf.kaiki-backup` the first time you change an idle time. See `docs/desktop.md`.

### Fixes
- The corner radius and border width of the Desktop section reach Hyprland's windows: `animations.lua` no longer sets a rounding of 12 on top of the theme's, and `theme.lua` applies both values itself. A `border_size` or `rounding` hard-coded in your own `hyprland.lua` after `theme.lua` still wins; remove it to follow the theme. Run `kaiki deploy apply` (or `kaiki theme switch` and `kaiki anim apply`) once to regenerate both files.
- The Settings window no longer shows dark crescents at its corners with a large radius: Hyprland draws no frame, shadow or blur around the shell's panel window, which draws its own.
- kaikid waits for the sounds it started before it exits, so a sound that has begun (the logout sound, say) is heard to its end instead of being cut off with the daemon.
- The calendar no longer writes into an Obsidian vault unasked. Notes go to its own `Local` folder until you pick a vault in the panel's "Vault:" row (now `Local` plus one "Obsidian: <name>" entry per vault) or with `kaiki calendar set-vault`; the choice is the new setting `~/.config/kaiki/calendar.json` (`{"source": "local" | "obsidian"}`). A vault you picked by name before stays selected. If you relied on the vault open in Obsidian being used on its own, pick it once.
- `SUPER + SHIFT + C` opens the calendar panel, as its description says; it used to open today's note in Obsidian. A config written before this release keeps its bind: change `kaiki calendar open` to `kaiki ui calendar` in `~/.config/hypr/keybinds/kaiki.lua`.
- `kaiki calendar open` (right click on the clock) works without Obsidian: a `Local` note opens as a file, and a day without a note opens the calendar panel instead of failing on an `obsidian://` link nothing handles.
- Every control in the configuration hub (SUPER + SHIFT + W) works from the keyboard: the arrows or `hjkl` move a focus ring over the buttons, switches and font lists, `Enter` or `Space` applies, `R` restores the theme default, `/` searches fonts and `Delete` removes a managed font file. Before, Animations, Clock & Overlay and Fonts needed the mouse, and the last row of Animations sat below the fold with no way to reach it; the tab now shows whole. The keys of the open tab are shown in the status line. See `docs/settings-hub.md`.
- `Esc` in the hub's font search leaves the search field; it used to close the whole hub and drop the filter.
- Two quick clicks in the configuration hub's Animations or Clock tab no longer lose the first one: the hub sends only the setting you changed, and `v1/anim.set` and `v1/overlay.set` merge it into the file instead of replacing the whole config (a request with every field still works).
- A `fonts.json` with a typo is reported as an error and left alone; before, the next font change replaced it with one theme's entry and the overrides of every other theme were lost. `anim.json` and `overlay.json` are treated the same way.
- kaikid rereads `overlay.json` before each write, so an edit made by hand is no longer undone by the next theme switch or `kaiki overlay toggle`. A deleted file is forgotten instead of being written back, and a theme switch that has to skip a broken `overlay.json` or `anim.json` says so in kaikid's log.
- Switching the Activate Linux watermark no longer saves the current clock as the theme's own, and a clock hidden with `kaiki overlay toggle clock` stays hidden when the theme changes. Whether the clock shows is now one setting for all themes; its style, position and size stay per theme.
- `kaiki sound` no longer rewrites `sounds.json` when the value is already in effect: setting a default does not create the file, and a file you formatted by hand keeps its formatting.
- `kaiki notify rule` and `kaiki notify layout` no longer lose a change the notification hub or the settings hub makes at the same moment, or undo it: every writer of `notifications.json` takes one lock (`flock` on `~/.config/kaiki/`, no lock file).
- `kaiki anim set` writes through kaikid when it runs, like `kaiki overlay` and `kaiki theme fonts`: the open hub shows the change, also with `--no-apply`.
- Two applies in the same millisecond (a pack right after a deploy, say) no longer share one rollback snapshot, where the second overwrote the first one's backup.
- A swiped notification leaves at once: it flies off and fades instead of burning behind a fading copy of itself, so the ones below close up right away.
- rofi no longer paints every second row cream with unreadable text: its built-in row colours now follow the theme.

### Sound
- Desktop events make a sound: notifications by urgency, the volume keys, a theme switch, the end of a pomodoro interval, a screenshot, a failed systemd unit and the login. The bundled theme is Shrine (`kaiki-shrine`): suzu bells, wooden clappers and a mokugyo tick, generated by KaikiDE itself and installed as a freedesktop sound theme. `kaiki sound` switches each event on or off, sets the volume (60 by default) or another installed sound theme, and replaces one event's sound with your own file; `kaiki sound off` silences all of it. Do Not Disturb silences everything but critical notifications. See `docs/sound.md`.
- Plugging in or pulling a USB device makes a sound (one for a whole dock, none for built-in devices, none for 3 s after kaikid starts and after waking from sleep), and so do connecting and disconnecting the charger. A draining battery warns at 25% and at 12%, once per discharge; the 12% warning sounds through Do Not Disturb. The charger and battery sounds need `upower`; none of it needs root or a udev rule. Each has its switch, such as `kaiki sound event device-added off`.
- A per-app notification sound now replaces the sound of the notification's urgency, is looked up in the active sound theme first, and follows `kaiki sound volume` and `kaiki sound off`. A sender's `suppress-sound` hint is honoured.
- The default screenshot binds play the shutter sound. A config written before this release keeps its own binds: add `kaiki sound play screen-capture` after `grim` to get it.
- Config packs carry `sounds.json`; a personal sound set with `kaiki sound event <id> file <path> --local` stays in `local.json`, which packs never export.

### Packs
- A pack can leave you a note: `"notes"` in `pack.json` (up to 5 lines of 200 characters) are printed by `kaiki pack apply` as `Note from the pack: …` in the plan, before the question and after the apply, and are `pack_notes` in `--json`. A note with a control, invisible or bidirectional character, or with padding spaces, makes the pack invalid. See "Notes from the pack" in `docs/deploy.md`.
- Add-on packs can share one repository: `kaiki pack apply --pack=<name> <git-url>` applies the pack in `packs/<name>/`, and `kaiki pack list <git-url>` shows the packs with their descriptions. Applying such a repository without `--pack`, or with an unknown name, lists the available packs. A repository that is a single pack works as before. See `docs/deploy.md`.
- Pack format version 2 (`"version": 2` in `pack.json`), for add-on packs such as a Neovim config or Japanese input. Version 1 packs apply exactly as before; an older KaikiDE refuses a version 2 pack by name. See "Pack format" in `docs/deploy.md`.
  - Each pack brings its own Hyprland file, `wm/hypr/user.d/<name>.lua`, so two packs no longer replace each other's `hypr/user.lua`, or yours. The default `hyprland.lua` loads `user.d/*.lua` after `user.lua`; a `hyprland.lua` installed earlier does not, and the plan says so with the block to add.
  - A `config` module carries an app's config: `config/<dir>/**` goes to `~/.config/<dir>/**`. A directory that already holds files of your own is skipped whole and named in the plan; `kaiki pack apply --replace-config=<dir>` lets the pack in and keeps each replaced file as `<file>.kaiki-backup`. Directories that start code, hold credentials or belong to KaikiDE (`systemd`, `autostart`, `git`, `hypr`, shells, browsers and more) are refused, and nothing is written through a symlink.
  - AUR packages go in `packages/pkg_aur.lst` and are printed as their own line (`AUR (with your helper): paru -S --needed …`), so the `sudo pacman -S --needed …` line holds only names pacman can install.
  - `kaiki pack list` shows what each pack carries, for example `[wm, packages, config: fcitx5]`.
- Packs can add buttons to the bar without replacing your Waybar config: a version 2 pack carries plugins in `plugins/<name>/plugin.json`, each button an icon and a program to run. The plan of `kaiki pack apply` shows every command before it asks, the program is started without a shell, and `kaiki deploy rollback` removes the plugin and its buttons. `kaiki plugin list|enable|disable` manages them; `kaiki pack list` and `kaiki pack export` know them. Plugins are not sandboxed: a button runs its program as you. See `docs/plugins.md`.
  - The starter Waybar config includes `~/.config/kaiki/generated/waybar-plugins.jsonc` and has `group/kaiki-plugins` in `modules-right`. A config written before this release shows the buttons after you add those two lines; `kaiki plugin list` says when they are missing.
- `kaiki deploy rollback` also removes the directories a deploy or a pack created, once they are empty again.

### Shell
- The apps hub replaces the Waybar tray: the bar's `󰀻` button or `SUPER + Tab` opens what runs in the background, with each app's own menu, and the open windows by workspace, to focus, close or switch to. With talismans it is a kamidana shrine shelf (plaques on a rope, torii gates), with stacks a plain filterable list. See `docs/apps.md`.
- Shell surfaces move: a panel that replaces another fades and rises in, hover and selection colours ease; windows and layers appearing are left to Hyprland's animations so nothing moves twice. Durations follow the theme's animation intensity and speed (SUPER + SHIFT + W); `minimal` turns it all off.

### Diagnostics
- `kaiki diag health` warns when Hyprland is older than 0.57 (the Lua config will not load), newer than the tested series, or its version cannot be read; `--json` carries `hypr_compat`. A weekly CI job builds `hyprimate` against the Hyprland Arch ships.

### Notifications
- Talismans glitch in and burn away through shaders: the slip tears into jolting bands with split colours and ghosts, and a ragged ember front climbs the paper.
- KaikiDE has its own notification hub and SwayNC is gone: the Quickshell shell now owns `org.freedesktop.Notifications`. Popups are ofuda talismans that glitch in and burn away (ink in light themes). `SUPER + N` opens the hub, where each app's notifications hang on their own rope, with a nook kept for the future mascot. Do Not Disturb hides popups but lets critical ones through. Actions, inline replies, images, and long text that expands and can be copied all work. See `docs/notifications.md`.
- kaikid is the notification daemon, not the shell: notifications and their history survive a shell restart, the Waybar bell works without the shell, and the hub only draws what kaikid keeps. Senders learn why their notification closed, and their images are kept as files only while something shows them.
- A System tab in the notification hub lists failed systemd units and `.pacnew` files; a click opens the unit's journal or the diff in a terminal. kaikid announces new ones with a notification (a unit at most once an hour) and needs no pacman hook. System notifications get "terminal": the full text and the journal around that moment.
- Per-app notification rules on the hub's new Rules tab or with `kaiki notify rule <app> mute|popup off|sound <name>`: mute an app, keep its popups off the screen, or give it a sound from the freedesktop theme. Critical notifications break through every rule. `kaiki notify rules` lists them.
- The notification history is kept on disk (`~/.local/state/kaiki/notifications.json`): the last 200 notifications from the past 7 days, text only, about 4 KB each. Set `"history": false` in `~/.config/kaiki/notifications.json` to keep it in memory only.
- New `kaiki notify toggle|open|close|clear|dnd`, and `kaiki waybar notify` for the bell, which shows the unread count. Both talk to kaikid.
- Upgrading: a config written before 0.3 still starts SwayNC, and then kaikid cannot receive notifications. Remove `hl.exec_cmd("swaync")` from `~/.config/hypr/hyprland.lua`, bind `SUPER + N` to `kaiki notify toggle`, take the `custom/notification` module from the default Waybar config, and uninstall `swaync`.
- `kaiki diag health` checks the shell (`qs -c kaiki`) instead of SwayNC.
- The hub moves smoothly: when a talisman burns or is swiped away, the rest slide into the gap and an empty rope folds away instead of the board jumping; piles fan out card by card; Clear all burns the board first. All of it follows the animation level and speed in the configuration hub, so `minimal` turns it off.
- Fixed in the hub before release: **Clear all** looked disabled; a collapsed pile's **clear** removed one card and left the next one invisible; transient notifications popped up blank; popups went blank on `kaiki notify clear`; a notification arriving during Clear all's animation was wiped; the Waybar bell stayed `off` until the first notification; the drawer still slid at `minimal`. Do Not Disturb now hides popups already on screen, nothing pops up over the open hub, and a sender's timeout wins for critical notifications too.
- `kaiki diag reload all` no longer runs `swaync-client` (`reload swaync` still does), `kaiki pack` carries `notifications.json`, and `kaiki notify layout` reports a `notifications.json` holding `null` instead of crashing.
- A popup held under the pointer goes on with the time it had left instead of starting over, and a notification whose button was clicked leaves the hub as it should.
- Swipe a talisman or a card to the left to dismiss it, in the popups and in the hub; it springs back if you let go early.
- A plain look for the hub: `kaiki notify layout stacks` swaps the talisman board for a narrow drawer with one pile of cards per app that fans out on click, and the popups for plain cards. The card's shape follows the theme: rounded in Kage, chamfered in Yomi, a ledger strip in Shiro. `kaiki notify layout talismans` switches back. The choice is saved in `~/.config/kaiki/notifications.json` and applies at once.

### Config
- `SUPER + Space` switches to the next input language (`kaiki lang next`): xkb layouts and, with fcitx5, its input methods, in the order of the bar's language menu. A config written before this release gets the bind by adding the line from `configs/defaults/hypr/keybinds/system.lua` to `~/.config/hypr/keybinds/system.lua`.
- The 0.1 copies that 0.2 kept after moving your files (`state.json`, `pomodoro.json`, `calendar.json` and `overlay.json` in `~/.cache/kaiki/`, `written.json` in `~/.local/share/kaiki/`) are removed on the first `kaiki` or `kaikid` run, once the new file is in place. Your `targets.yaml` and `local.yaml` in `~/.config/kaiki/` are left alone. A downgrade to 0.1 no longer finds its state.
- Packs exported by 0.1 no longer apply: `kaiki pack apply` refuses a pack with `pack.yaml`, `local.yaml` or `targets.yaml` and names the file to convert to JSON.
- `kaiki config explain [domain[.field]]` says where each setting in force comes from: the value, the layer that set it (`default`, `theme`, `user`, `user-theme`, `local`) and the file to edit. `kaiki config explain overlay.clock.style` answers "why is my clock editorial"; with no argument it lists animations, the clock, fonts, sounds and notifications. Only the fields you changed read as yours, also where a file saves the whole look for a theme. The status replies of `kaiki.sock` carry the same answer as `sources`. Every settings key is now listed on one page, `docs/config.md`, with its values and default, and a list of what is fixed in the code.
- The settings hub shows where a value comes from: in Animations, Clock & Overlay and Fonts an accent dot marks each setting you changed, and the status line names the source of the focused control, for example `from anim.json (your override for kage) · R: back to theme default`.
- `kaiki config files` lists every file you may edit, by group, with its state: `missing`, `yours`, `broken` (with the parse error), `generated` (with what to change instead), and for templates `built-in` or `overridden`. `kaiki config edit <id>` opens one in `$VISUAL` or `$EDITOR`, and `kaiki config edit --override <template>` first makes your own copy of a built-in template. The settings hub has the same list as its own section, Files (`kaiki ui settings files`): `Enter` opens the file, `Y` copies its path, `G` goes to the section that edits it. Only listed files open; a path is refused.
- The header of the generated `hypridle.conf` no longer says "Safe to edit": the file is rewritten by `kaiki deploy apply` while it keeps its first line, and the header now says so and how to keep your edits.

### Themes
- Theming Obsidian, Telegram Desktop and Chromium is now opt-in: `kaiki theme switch` no longer writes a snippet and `appearance.json` into every Obsidian vault, or theme files for Telegram and Chromium that you must still load by hand. It reports them as `skipped (off in targets.json)`. To switch them back on, put `{"builtin": {"obsidian": true, "telegram": true, "chromium": true}}` into `~/.config/kaiki/targets.json` (an example is in `docs/examples/targets.json`). Files written earlier stay as they are. The same key switches any other built-in target off, for example `"waybar": false`.
- Fix: rofi's error dialog (for example "Failed to execute" from an app whose program is gone) is readable again. Its text used rofi's built-in dark teal instead of the theme's colors; `theme.rasi` now maps rofi's own palette names to the theme, so the next theme switch fixes it on an existing install too.

### Removed
- **Breaking:** `kaiki deploy pack` is removed, without a deprecation release, because it wrote a pack into your config without showing a plan or asking. It now exits 2 and changes nothing; use `kaiki pack apply <path>`, which takes the same packs (a directory without `pack.json` too) and the same `--dry-run` and `--only`, shows the plan and asks first. In a script, add `--yes`. With it goes the one way a pack could write `local.json` (from a pack without a manifest): that file is machine-local and no pack carries it.
- The "Activate Linux" watermark is no longer part of KaikiDE: the overlay, its switch and language chooser in the configuration hub, `kaiki overlay activate` and `kaiki overlay toggle activate` are gone (the two commands exit 2 and point here). An `activate_linux` block in an existing `overlay.json` is ignored and dropped the next time the file is written. For the same watermark, install the upstream [`activate-linux`](https://github.com/MrGlockenspiel/activate-linux) from the AUR and start it from your own Hyprland file or config pack.
- The `extras` deploy profile does nothing. `--profile=base,extras` is still accepted in this release and reports one `skipped` line; `~/.config/kaiki/extras.json`, which nothing read, is no longer written and can be deleted. The name will be rejected in the next release.
- `kaiki theme switch` no longer migrates files left by the unreleased prototype: `theme-switch` blocks in `swaync/style.css`, `rofi/config.rasi` and `rofi/dmenu.rasi`, the `arch-rice` snippet in Obsidian's `appearance.json`, and `nvim/lua/plugins/z_arch_rice.lua`. Entry files that exist are now never rewritten.

## 0.2.0

### Waybar
- The language button opens a dropdown of input languages instead of cycling, and shows `JP` while fcitx5's mozc is active: it lists Hyprland's xkb layouts together with the input methods of fcitx5's current group when fcitx5 runs. Scroll still switches; `kaiki lang` lists and switches from a terminal. fcitx5 stays optional. An existing `~/.config/waybar/config.jsonc` keeps the old `hyprland/language` button; use the `custom/lang` module from the default config to get the dropdown.
- More clicks on the bar: right click on the launcher opens the themes, right click on the clock opens today's daily note (`kaiki calendar open`), the CPU, memory and temperature cells open Mission Center on click and htop on right click, and right click on the volume cell opens pavucontrol. `pavucontrol`, `mission-center` and `htop` are optional dependencies.

### Packs
- `kaiki pack apply <git-url>` installs an add-on pack (a Neovim config, a language pack) straight from its git repository, the way `kaiki theme import <git-url>` takes a theme repository. The plan shows the pack's name, version, description and homepage from `pack.json` (new optional fields `pack_version` and `homepage`), and the packages it needs with the `pacman` command to install them; kaiki never installs packages itself.
- `kaiki pack apply` now asks before writing, like `kaiki deploy apply`: it shows the plan and asks `[y/N]`, and outside a terminal it needs `--yes`.
- A pack no longer overwrites a config you wrote: the file is kept as `<file>.kaiki-backup` first, as a theme switch does, and the plan and the result say where.
- A config pack and a theme repository's wallpaper pack (both `pack.json`) can no longer be mistaken for each other: `kaiki pack apply` and `kaiki theme import` refuse the other kind and name the right command.

### Config
- Settings, state and cache follow XDG. `~/.config/kaiki/` holds only settings, all JSON: `overlay.json` moves there from `~/.cache/kaiki/`, and `targets.yaml` and `local.yaml` become `targets.json` and `local.json`. The active theme and wallpapers (`state.json`), `pomodoro.json`, `calendar.json` and the theme write ledger (`written.json`) move to `~/.local/state/kaiki/`. `~/.cache/kaiki/` keeps only files KaikiDE rebuilds, so clearing it no longer resets the theme or the clock.
- The first `kaiki` or `kaikid` run after the update copies your files to the new places, converting the YAML ones to JSON; the old copies are kept and nothing is overwritten.
- New setting `default_theme` in `~/.config/kaiki/theme.json`: the theme a fresh install or a new machine starts with.
- `kaiki pack export` writes `pack.json` and carries `theme.json`; packs exported by 0.1 (`pack.yaml`, `targets.yaml`) still apply.

### Shell
- The volume and brightness keys show an on-screen display: a themed pill with an icon, a level bar and the percentage that fades out after 1.5 s, with a distinct muted state. The keys and the Waybar volume cell (scroll and the mute click) call the new `kaiki osd <volume|brightness> <up|down|mute>`. Volume can still go above 100%.
- The default Waybar drops the brightness cell; brightness is on the keys.
- Existing installs keep their `~/.config/hypr/keybinds/media.lua` and `~/.config/waybar/config.jsonc`, so they get the OSD only after copying the new ones from the defaults (`configs/defaults/`).

## 0.1.1

### Themes
- Yomi has a new fastfetch logo: an original drawing of a jiangshi with spirit flames, replacing the Pepper&Carrot sketch.

### Shell
- Every new kitty window opens with `fastfetch` when fastfetch is installed and the `--with-shell` block is in `~/.bashrc`; shells nested in that window stay quiet.

## 0.1.0

### Keybinds
- New default binds: fullscreen and maximize, move, swap and resize windows from the keyboard, toggle split, workspace 10, a scratchpad, workspace scrolling, and screenshots (`Print` / `SUPER + P` for an area, with `SHIFT` for the full screen) saved to `~/Pictures/Screenshots` and copied to the clipboard.
- `grim` and `slurp` are required dependencies for the screenshot binds.

### Themes
- Fix: a theme switch no longer loses a config you wrote. Targets used to overwrite files such as `~/.config/starship.toml`, `fastfetch/config.jsonc`, `hyprlock.conf` and the GTK configs, at install and on every switch, and rollback did not restore them. Now a file KaikiDE did not write is first kept as `<file>.kaiki-backup` (a ledger tells its own output from yours), and the switch prints where.
- Each theme has its own fastfetch logo (`"fastfetch": {"logo", "width", "tint"}`), shown in kitty through the `kitty-direct` logo type. The built-in themes ship line drawings by David Revoy (Pepper&Carrot, CC-BY 4.0), tinted to the theme's accent on every switch. User logos go in `~/.local/share/kaiki/logos/`; theme bundles and `kaiki pack` carry them.
- Wallpaper packs and theme repositories: a bundle with `pack.json` adds wallpapers to an existing theme, built-in ones included, and can make one of them the theme's wallpaper. `kaiki theme import <git-url>` clones a theme repository and imports every theme and pack in it, so art that cannot ship with KaikiDE lives in its own repository, as in HyDE.
- Fix: a theme import refused for an id collision says which theme collided and where it lives, for example `theme "yomi" already exists as a built-in theme (bundle yomi.tar.gz carries that id)`, and the theme panel wraps the message instead of cutting it after "theme already exists:". A bundle's file name need not match the theme inside it, so the cut message read like a failure of the wrong theme.
- Fix: Neovim loads the `kaiki` colorscheme again. Theme icons (Nerd Font glyphs) were written to `kaiki_palette.lua` as `\U...` escapes that Lua rejects, so the palette failed to load and Neovim fell back to another colorscheme.

### CLI
- `kaiki help` lists every command with a one-line summary; an unknown command points to it.
- Builds from a checkout carry their commit: `0.1.0.r5.gbdc695d` five commits after `v0.1.0`, with `.dirty` for uncommitted edits (`scripts/version.sh`). `make build`, `install.sh` and the package use it, and `kaiki diag health` shows it.
- `kaiki caffeine <status|toggle|on|off>` keeps the screen awake through a systemd idle inhibitor that hypridle honors.

### Waybar
- The default bar is now a row of floating islands: a launcher, workspaces, the clock with Pomodoro, CPU, memory and temperature, volume, keyboard layout, brightness, network, the battery, the theme button, notifications and the tray.
- The battery is a coffee cup (`kaiki waybar battery`); a click toggles caffeine mode, which fills the cup. It replaces the separate idle inhibitor button.
- One button for looks: the theme switcher on the left click, the configuration hub on the right, and the wallpaper on scroll.
- The Wi-Fi network name is shown only in the tooltip.

### Packaging and releases
- `packaging/PKGBUILD` builds from a reproducible source tarball (`scripts/source-tarball.sh`) and runs the tests in `check()`.
- A tag `v<pkgver>` publishes a GitHub release with the source tarball and `SHA256SUMS`, after building the package from that tarball in a clean Arch container.

### README
- Short: what KaikiDE is and what sets it apart from HyDE, the themes, and how to install, update and uninstall. Keybinds are in `SUPER + /` and the comments of `~/.config/hypr/keybinds/*.lua`, commands in `kaiki help` and `docs/`, install details in `docs/deploy.md` (now with "Update" and "Uninstall and what stays behind"), development in `CONTRIBUTING.md`.
- Screenshots of the built-in themes, the configuration hub with the notification center, and the theme selector (`docs/media/`), recorded by `scripts/showcase/showcase.sh` in an isolated nested session that also builds a demo page.

### Installer
- `scripts/update.sh` updates an installed KaikiDE from its checkout: it pulls with `--ff-only` (refusing over local changes), rebuilds and reinstalls through `install.sh` with the install-time choices kept, and regenerates the active theme. `--check` only reports whether an update is available, `--dry-run` shows the incoming commits and the plan.
- The installer imports the `kaiki-theme-base` theme repository (Yomi's default wallpaper) after deploy; `--skip-theme-repos` skips it and `--theme-repo=URL` adds another, such as `kaiki-theme-extra` with the fan themes. A failed import never fails the install.
- The default file manager is Thunar (GTK, themed by the GTK target) instead of Dolphin.
- Programs the starter configs start or bind (`awww`, `hyprlock`, `hypridle`, `uwsm`, `thunar`, `wireplumber`, `brightnessctl`, `libnotify`, `papirus-icon-theme`) are now hard dependencies.
- `kaiki deploy apply` shows its plan and asks before writing; outside a terminal it requires `--yes`.
- Shell setup (`--with-shell`) and TTY1 autostart (`--with-autostart`) are opt-in; `install.sh` asks for each.
- `scripts/install.sh` offers to build `hyprimate` (`--with-hyprimate` / `--skip-hyprimate`); a failed build keeps native animations.
- `kaiki anim build-hyprimate` builds a pinned upstream commit (`--ref` to override) and verifies toolchain archive checksums.

### Diagnostics
- `kaiki diag health` no longer reports on the git repository in the current directory; its JSON output has no `git` key.

### Docs
- The asset rule is looser: bundled art needs a recorded source and author (and license when it has one) and must not be art its author forbids redistributing; art with unclear terms goes in separate theme bundles.
- Docs describe only what the code does: `local.yaml` is a reserved machine-local file name that KaikiDE does not read yet, and the UI mode is chosen per call with `kaiki ui --mode`, not in config.
- `rofi` is documented as the default launcher, `hyprlock` as the installed lock screen, and 18 theme targets everywhere.

### Keybind reference
- Read Hyprland 0.57 Lua binds, whose `hyprctl` dispatcher is opaque, through bind `description`s.
- Order entries by config order and group them by a `[Group|Subgroup]` description prefix.
- Split the default keybinds into per-group modules under `hypr/keybinds/`.

## Pre-release history

The project was developed as a Go replacement for an earlier Python + GTK3 prototype, migrating one live surface at a time (strangler fig).

- **Phase 0:** `kaiki` skeleton, linters, `Makefile`, docs and ADRs.
- **Phase 1:** Hyprland IPC client (`platform/hypripc`) and `kaiki diag`.
- **Phase 2:** atomic writes, kitty IPC, theme engine (`internal/theme`), asset manifest (`internal/assets`), animations (`internal/anim`).
- **Phase 3:** `kaiki.sock` protocol, D-Bus, calendar with Pomodoro, `kaikid` daemon.
- **Phase 4:** overlays, menus, and the `bubbletea` TUI. The `gotk4` UI was later retired by ADR-0006 and the pure-Go overlays by ADR-0007.
- **Live cutover (M0–M4):** the installed `kaiki`/`kaikid` binaries replaced prototype scripts for Waybar, Pomodoro, diagnostics, menus, themes, wallpapers, the desktop clock, and animations.
- **M5:** Quickshell QML UI ([ADR-0006](docs/adr/0006-quickshell-pretty-ui-and-templates.md)), user-overridable theme templates, Arch `PKGBUILD`, and `internal/deploy` with clean-Arch Docker verification.
- **M6.1:** the `kage`, `yomi`, and `shiro` themes with verified non-AI assets; theme `clock`/`ui` style bundles.
- **M6.2:** UWSM session autostart, `hyprlock` and `hypridle`.
- **M6.3:** HyDE-style default bundle with snapshot rollback, config packs, and Quickshell overlays ([ADR-0007](docs/adr/0007-hyde-deploy-packs-lock-and-quickshell-overlays.md)).
- **M6.4:** theme fonts across built-in targets, declarative `targets.yaml`, portable theme bundles, and `pack.yaml` DE packs.
- **M6.5 (partial):** MIT license, CI, README, English-only sources, and a squashed public history.
