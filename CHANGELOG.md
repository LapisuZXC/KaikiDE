# Changelog

All notable changes are recorded here. `0.1.0` is the first tagged release; the pre-release history below covers development before it.

## Unreleased

- **The window of fcitx5 follows the theme:** the list of words you choose from when typing Japanese or Chinese has the colors, the corners and the font of the theme, and changes with it at once. A theme you chose for fcitx5 yourself stays; `"fcitx5": false` in `targets.json` switches it off ([theme.md](docs/theme.md))
- **zsh and fish next to bash:** `kaiki deploy apply --with-shell` sets up your login shell with the Starship prompt, Neovim as the editor and the fastfetch greeting; `--with-shell=bash,zsh,fish` names the shells. In zsh it also turns on completion and uses `zsh-autosuggestions` and `zsh-syntax-highlighting` when they are installed. The installer asks about the shell you have. No shell is installed and your login shell is not changed ([deploy.md](docs/deploy.md))
- **`kaiki deploy rollback` keeps the lines you added to `~/.bashrc` and `~/.bash_profile`** after the install. Without `--all` it put the whole file back as it was, or deleted one KaikiDE had created, and your lines were lost
- **Messages and docs name the right release:** the "Activate Linux" watermark, `kaiki deploy pack` and the `extras` profile went in 0.3, not in 0.5.

## 0.7.0

- **A second launcher: the eyes.** Every application is an eye over your blurred desktop; all of them look at the one you choose, and with the `gaze` animation the chosen eye becomes the window it opens. Type to find, arrows or `Tab` to move, `Enter` to start. The launcher belongs to the theme (`ui.launcher`): Yomi has the eyes, the others rofi. A Yomi you already have gets them with `kaiki theme import https://github.com/LapisuZXC/kaiki-theme-base`, which `install.sh` runs too. Choose another for a theme under Desktop in the settings hub or with `kaiki theme ui set --launcher=eyes`. What comes first, what is hidden and what it says to you are in `~/.config/kaiki/launcher.json` ([launcher.md](docs/launcher.md))
- **The launcher opens and closes with the animation of your windows,** in the style you chose. You can drag it, and a hub or the theme switcher that opens closes it
- **Floating windows open with the window effect too,** as tiled ones do. This and the launcher's animation need the plugin built again: save your work, run `kaiki anim rebuild-hyprimate` and log in again
- **The launcher key is now `SUPER + A`** in new installs, in place of `SUPER + D`, and opens the launcher you chose, as does the button on the bar. Your own Hyprland and Waybar files are not changed, so your old key stays: put `kaiki ui launcher` in place of `pkill rofi || rofi -show drun` in `~/.config/hypr/hyprland.lua` and `~/.config/waybar/config.jsonc`. `kaiki theme ui status` names the files that still open rofi. Restart kaikid and the shell after the upgrade: `systemctl --user restart kaikid kaiki-shell`
- **A theme can allow oddities** (`oddities` in `theme.json`): one of the launcher's eyes then watches you

## 0.6.1

- **A theme can bring colors for reading** (`reading` in `theme.json`): for text, new words, words being learned, furigana and words to review. Yomi has them; the reader of the Japanese pack uses them. Importing a theme again adds them to a copy you have not edited.
- Fixed: after a theme switch, windows that were already open could keep the animation of the old theme, such as Kage's smoke in Shiro

## 0.6.0

### Upgrading from 0.5
- `scripts/update.sh` updates KaikiDE. Your own Hyprland files are not changed, and every part stays on until you switch it off.
- **Two packages are new: `firefox` and `sddm`.** Your default browser stays, and the login screen stays off until you run `kaiki login enable`.
- **Scripts:** `kaiki theme delete` now needs `--yes`, `kaiki theme wallpaper` needs `next` or `prev` to switch, and `kaiki assets list --json` no longer has `sha256`.
- **Some fixes need a hand in files you already have:** the Mute key and the launcher's command button, both described below. If you installed with `--skip-theme-repos`, run `install.sh --skip-theme-repos` once more.

### Parts you can switch off
- **The notifications can be switched off** (`kaiki feature off notifications`, or Parts in the settings hub), for those who prefer another notification daemon. The popups, the hub, its keybind and the bell on the bar go, and the name on the session bus is free at once. The history, the rules and the settings stay. KaikiDE's own messages, such as reminders and system problems, go to the daemon that takes over, and Parts says which one that is.
- **The clipboard history can be switched off** (`kaiki feature off clipboard`, or Parts in the settings hub). Recording stops at once and does not return at the next login; the panel, its keybind and the menu go. What was recorded stays until you run `cliphist wipe`.
- **The apps hub can be switched off** (`kaiki feature off apps-hub`, or Parts in the settings hub), with its keybind and its button on the bar. Tray icons then have no place to show, unless you add Waybar's `tray` module. A bar config you edited keeps the old button, which does nothing then.
- **The level popup of the volume and brightness keys can be left out:** `kaiki desktop set --osd-show=off`, or Desktop in the settings hub. The keys still work and make their sounds.

### Installing and repairing
- **Firefox comes with KaikiDE.** A fresh Arch has no browser, and the desktop now brings one. Your default browser is not changed, and its colours follow the theme once the Pywalfox extension and `pywalfox` are installed.
- **The graphical login screen is part of KaikiDE.** `sddm` comes with the package and a new install turns the screen on, after asking; `--skip-login` keeps the text login, and a login screen you already have is left alone. An update installs `sddm` but changes nothing: turn the screen on with `kaiki login enable`.
- **A Repair button when an update breaks KaikiDE.** After an update that leaves Quickshell or hyprimate behind, a notification says so and offers the repair, as does the System tab. It builds in the background and asks for your password in a window.
- **`scripts/repair.sh` repairs what a system update breaks.** It rebuilds Quickshell when Qt has moved on without it, rebuilds hyprimate for a new Hyprland and restarts `kaikid` or the shell when they are down. `--check` only reports.
- **An update no longer imports the base themes you declined.** `scripts/update.sh` forgot `install.sh --skip-theme-repos`. An install made before this version has not recorded the choice: run `install.sh --skip-theme-repos` once more.
- **An update renews a base theme you have not edited.** `kaiki theme import` used to refuse any version other than the installed one.

### Animations and themes
- **Yomi's windows open with `gaze`** in place of `swarm`. An update brings the new Yomi and you see it after the next switch to the theme; an animation you chose for Yomi yourself stays, and so does a Yomi you edited.
- **New window animation `gaze`:** black-and-white inked eyes that watch the pointer. A window opens as one great eye, crumbles into eyes when it closes, leaves them in its wake when it moves, and drives over them when it grows. Choose it under Animations or with `kaiki anim set --style gaze`; it needs the hyprimate engine. Yomi has it by default.
- **A tiled kitty with blur plays its window animations again,** in every hyprimate style. Its shadow reached past the screen edge, and hyprimate then drops the effect; a tiled kitty now has no shadow while blur is on.
- **hyprimate's window animations work right after login.** Two programs load the plugin at login; when `kaiki` came second, it took the refusal for a broken plugin and switched to the native animations until the style was changed.
- **`kaiki anim set --dry-run`** shows the animation settings a change would lead to, without saving or applying them.
- **Every wallpaper changes equally fast,** whatever its size. `kaikid` keeps an unpacked, screen-sized copy of each PNG or JPEG wallpaper in `~/.cache/kaiki/wallpapers`: 6 to 10 MB each on a 1080p screen, 512 MB at most in all. Your files are not changed, and the folder can be deleted at any time. The first change to a new wallpaper still reads the whole file.
- **A theme switch is faster and lighter:** Hyprland reads its config once for the colors and the animations together, not twice.
- **The app launcher shows your theme's sprite,** the one fastfetch shows, in place of the wallpaper. A theme without one keeps the wallpaper there.
- **The launcher's button for running a command** has its icon in new installs. To add it to yours, set `display-run` in `~/.config/rofi/config.rasi`.
- **Yomi and Shiro have no delete button in the theme panel,** as before 0.5.0; `kaiki theme delete` still removes them. The button on the active theme's row is readable again.
- **`kaiki theme delete` asks first,** and shows what goes. A script has to pass `--yes`; without it and without a terminal nothing is deleted. The theme panel works as before.
- **`kaiki theme delete` backs up wallpapers in folders too.** It used to remove the folders you had made among a theme's wallpapers without a backup or a word. `--dry-run` and the report count them now.
- **`kaiki theme delete` backs up the cursor themes it removes** and counts them in its report; they used to go without a copy.
- **`kaiki theme wallpaper` without `next` or `prev` shows the current wallpaper.** It used to switch to the next one.
- **A program that hangs no longer blocks theme changes.** What a theme, font or wallpaper change starts, your `reload_cmd` in `targets.json` included, is stopped after 30 seconds. Before, `kaikid` waited for it until it was restarted.

### Panels and hubs
- **The apps and notification hubs work from the keyboard.** The arrows reach everything a click does: open, dismiss, reply, a notification's own buttons, an app's menu, a workspace, closing a window. The foot of the hub names the keys ([list](docs/panels.md#keys)).
- **The clipboard panel works from the keyboard alone:** `Shift + Delete` deletes an entry, `PageUp` and `PageDown` turn pages, `Tab` goes to Wipe, and a line at the foot names the keys. An entry that could not be copied, deleted or wiped now says why; the panel used to close as if it had been copied.
- **The calendar panel works from the keyboard alone:** `Enter` goes to the day's tasks and ticks one, `Delete` deletes it, `A` adds one and `Tab` reaches every button. The letters work in a Russian layout too, and `Esc` in a half-typed task goes back to the month in place of closing the panel.
- **The theme panel deletes a theme with `Delete`,** pressed twice, and `Tab` reaches its buttons. Its letters work in a Russian layout too. The mouse no longer moves the selection, so `E` exports the theme you chose with the keys.
- **The settings hub opens three to four times faster.** It builds a section when you first go to it, not all ten at once.
- **The hubs are easier to read:** no text below 11 px, names on the plaques of the app shelf stand out in light themes, and a gate grows with its windows instead of letting them run over the title.
- **Wipe in the clipboard panel asks for a second click,** and `Esc` takes it back. One click used to clear the whole history.
- **Deleting a task in the calendar panel asks for a second press,** and a task that could not be added says why.
- **Delete after a click on ✕ in the font settings removes the row you clicked.** It acted on the row the keyboard was on before.
- **`Esc` in a reply goes back to the notification** and keeps the text, instead of closing the hub.
- **The apps hub and other window lists no longer fail** when many programs ask Hyprland at the same moment.
- **Rows of a scrolled list no longer run over its frame** in the theme panel, the calendar and the settings.

### Notifications
- **A fullscreen window is left in peace.** Popups wait in the notification hub while one is in view, with their sound and the unread count; critical ones still show. `Show over fullscreen windows` in the settings hub, or `kaiki notify settings --popup-fullscreen=true`, brings them back. The screen no longer locks or turns off over a fullscreen video or game; a maximized window does not count.
- **Reminders and the pomodoro timer keep notifying when the session bus was late or restarted.** `kaikid` connected to it once, at its start; without that connection a reminder counted as shown and was lost, without a word in the log.
- **A popup that is updated stays in place** and only its text changes, for example a download's progress. It was made anew each time, which could not be read at many updates a second and took half a core; now it takes a tenth of that.
- **Popups no longer run off the bottom of a low screen:** scroll with the mouse wheel to reach those that do not fit.
- **`kaiki notify dnd` in a terminal shows whether Do Not Disturb is on.** From a bar or a keybind it switches, as before.
- **An unreadable copy of the notification history no longer stays for good.** `notifications.json.broken` is deleted when the history is turned off, and after 7 days, like the history itself.

### Plugins (experimental)
- **Plugins can work in the background** (`service` in `plugin.json`, experimental `api: 2`). The program runs while the plugin is on, has a memory limit, is stopped when it keeps crashing, and ends with the plugin and at logout. The plan of `kaiki pack apply` names it before you agree. See [`docs/plugins.md`](docs/plugins.md#service).
- **Plugins switched at the same moment are all remembered,** and the button of a plugin turned off while `kaikid` starts no longer returns to the bar.

### Settings, keys and languages
- **The order of input languages can be set:** `kaiki lang order xkb:ru xkb:us im:mozc` is the order of `SHIFT + ALT`, the bar's button and its menu. `kaiki lang order reset` goes back to the order of `kb_layout`.
- **A held Mute key mutes once** instead of switching back and forth. This is in the starter keybinds: in a config you already have, take `repeating = true` out of the `XF86AudioMute` line of `~/.config/hypr/keybinds/media.lua`.
- **`kaiki config files` and the Files tab list `lang.json`,** the order of your languages, and say when it cannot be read.
- **The settings files keep keys KaikiDE does not know,** such as those of a newer version: `desktop.json`, `sounds.json`, `anim.json`, `overlay.json`, `fonts.json`, `ui.json` and `lang.json`.
- **Animation, font, clock and language settings changed by two programs at once are all kept,** for example by a command while `kaikid` starts at login. The other settings files had this already.
- **Sound settings changed at the same moment are all kept,** also when several commands and the settings hub write at once.
- **A sound setting changed right after login no longer jumps back** for a moment to its old value.

### Command line
- **`--help` works on every subcommand,** for example `kaiki theme switch --help`: it prints the usage and does nothing else. Many answered with an error.
- **An access token in a pack or theme URL is no longer printed** when the download fails, nor in the report of `kaiki pack apply`.
- **`kaiki assets list --json` no longer has `sha256`:** computing it read every wallpaper whole each time the hub showed them.

## 0.5.0

### Upgrading from 0.4
- `scripts/update.sh` updates KaikiDE. Your own Hyprland files are not changed.
- **The themes Yomi and Shiro moved to [kaiki-theme-base](https://github.com/LapisuZXC/kaiki-theme-base).** KaikiDE itself has Kage, and the installer brings the other two. If you use one of them, it stays after the upgrade. `scripts/update.sh` brings its wallpapers back by itself, unless you have edited the theme; then, or after upgrading the package alone, run `kaiki theme import https://github.com/LapisuZXC/kaiki-theme-base --keep` once. `--keep` adds only the wallpapers to a theme you have edited.
- **Your language key stays as it is,** `SUPER + Space` unless you changed it. New installs have `SHIFT + ALT`; to have it too, copy that part of `configs/defaults/hypr/keybinds/system.lua` over the bind in your `~/.config/hypr/keybinds/system.lua`.
- **Wine is not added by an update.** Run `./scripts/install.sh --with-wine` for it. A new install with `--yes` includes it; `--skip-wine` leaves it out.
- **The border shimmer is off by default.** It redrew the screen 60 times a second even on an idle desktop, which kept Hyprland at 12–16% of a CPU core instead of about 2%. Whoever has changed an animation setting before has it saved as on, for each theme: turn it off in Settings → Animations → Border shimmer.

### Windows programs
- **Windows programs through Wine, out of the box.** `install.sh` installs Wine and prepares `~/.wine`, so that an `.exe` opens with a double click, fullscreen included. It asks first; `--yes` counts as a yes and `--skip-wine` declines. An update never adds it: run `./scripts/install.sh --with-wine` for that. A `~/.wine` you already have is left alone. Windows are as large as your monitor's scale asks for, and Japanese text shows. On a kernel that is not from the Arch repositories the installer leaves Wine out and says why. `kaiki wine driver` switches between Wayland and X11, and `kaiki wine reset` starts over without deleting anything.

### Packs
- **KaikiDE knows which packs are installed.** `kaiki pack list` without a source shows them. A pack that would overwrite another pack's file is refused unless you pass `--take-over`, `kaiki deploy rollback` keeps pack files you edited since (a theme switch is no edit), and Hyprland reloads after a pack or a rollback changed its binds. Apply a pack you already have once more to record it. If you applied it with 0.4 and switched themes since, a rollback keeps its `anim.json` and `overlay.json`: 0.4 left no record that tells the switch from an edit.
- **`kaiki pack remove <name>` takes a pack away again.** Its files go, what they replaced comes back, and files you edited are kept or moved aside. Its binds and their tab vanish at once, also from an open keybind board. The report says what stays, packages included; `--dry-run` shows the plan and `kaiki deploy rollback` brings the pack back. For a pack you applied before this version, apply it once more first, so that its package names are taken out too.
- **`kaiki pack disable <name>` switches a pack off without removing it,** and `kaiki pack enable <name>` switches it on again. Its Hyprland files and plugins stop working at once and your edits of them are kept. Its app config, themes, fonts and package names stay, and the report names everything of the pack that is still in force, such as a `hypr/user.lua` or a bar it brought. A new version of a disabled pack stays off. `kaiki pack list` says when a file was renamed by hand and the pack is not as on or off as it should be.
- **Upgrading a pack keeps your edits and cleans up after the old version.** A file you edited now stays when you apply a pack again; if the pack changed it too, its new version is put in `~/.local/state/kaiki/packs/<name>/new/` and the report says where. `--replace-edited=<file>` or `=all` takes the pack's version and keeps yours. Files and package names the new version no longer has go away.
- **Applying a pack leaves blank lines and order in your package lists alone.**

### Plugins (experimental)
- **Plugins can have a window.** A plugin with `"api": 2` may bring a panel in QML. `kaiki ui plugin:<name>` opens and closes it, from a key, a bar button or the plugin's page in the settings hub. It has the look of the theme and follows the plugin's settings. It runs in a process of its own, so a panel that hangs or crashes leaves the shell and the bar alone; it is not a sandbox, and the plan of `kaiki pack apply` names every file of it ([`docs/plugins.md`](docs/plugins.md#panel)).
- **Plugins can show live text on the bar and have settings.** A plugin with `"api": 2` may bring a program whose output its bar cell shows as it changes, and rows for the settings hub: a switch, a choice, a number or a line of text. They are on the plugin's page, `SUPER + SHIFT + W` → **Parts** → the plugin under its pack, where it can also be switched off; in a terminal, `kaiki plugin settings|set|reset`. Keys that run a plugin's button are free while it is off. The plan of `kaiki pack apply` names every program that keeps running. `api: 2` is experimental ([`docs/plugins.md`](docs/plugins.md)).

### Settings (`SUPER + SHIFT + W`)
- **Parts in the settings hub.** `SUPER + SHIFT + W`, then `0` (or `kaiki ui settings parts`), shows what KaikiDE is put together from. **Built in** has a switch for the calendar: turned off, its section leaves the hub and its open window closes. **Packs** lists the installed packs with their state. Open one to read what turning it off, turning it on or removing it would do to each file, and do it from there.
- **The calendar can be switched off.** `kaiki feature off calendar` stops the reminders, the Pomodoro timer and the watch on the notes folder, empties the bar timer and drops the two tabs from `kaiki tui`; `kaiki feature on calendar` brings them back. It applies at once, updates do not reset it, and your notes and settings stay. Its keybinds go with it, on whatever key you put them, and the key is free for applications; your Hyprland files are not changed. The click on the clock then does nothing. `kaiki feature list` shows the parts, `--dry-run` what would go.
- **The theme's font in more apps.** Add a program (Pritunl, for one) in the settings hub under Fonts → Other apps, or under `font_apps` in `targets.json`, and it gets the theme's fonts in place of those it names. LearnHarness gets a plugin that follows the theme's font, and Telegram can be restarted when the font changes; both are off until you switch them on.

### Themes and languages
- **`kaiki theme import` can be repeated.** A theme you already have unchanged no longer stops the import: its wallpapers, logos, fonts and cursors are added and your settings for it stay. In a repository with several themes, one that cannot be imported no longer keeps the others out.
- **`SHIFT + ALT` switches the input language,** through all of them: layouts and fcitx5 methods. It replaces `SUPER + Space` in the default keybinds and works on the lock screen too. If your `kb_options` has `grp:alt_shift_toggle`, remove it. The keybind board shows such a pair of modifiers as one row.

### Look
- **The Japanese of the Kaiki style** is whole words now, as long as each word is: 設定 beside Settings, 早見表 beside the keybind board, and on the board 怪奇 for Kaiki, アプリ for Apps, メディア for Media, スクショ for Screenshots, 本体 for System, 窓 for Windows, 作業場 for Workspaces. A group named `Tools` has one too, 道具. On the keybind board the word now closes the line of its group at the right, so group names line up. A mark of your own group is a Japanese word of up to eight kanji and kana, ー and ・ included: `[Japanese:日本] ...`, `[Games:あそび] ...`.
- **Clipboard history** shows a small preview of every copied picture.
- **The memory icon on the bar** is drawn right in a theme whose font has no icons, such as a pixel font. Switch to the theme once more to get it.

### Fixed
- **`kaikid` lets a sound end** also when it is stopped while it is still starting.
- **`kaiki deploy rollback` keeps an Oh My Bash you have added to.** It used to delete the whole directory a deploy had cloned, with your themes and plugins in it; only `--all` looked first.

### Performance
- **The notification hub** builds its talismans when it opens and no longer keeps a full history of 200 of them behind a closed drawer: some 60 MB less memory until the hub is first opened, and a notification takes the shell a third of the CPU time.
- **Panels and the volume and brightness display** open some 30 ms sooner after a key press: the call goes through `kaikid` to the running shell instead of starting `qs` each time.
- **Switching themes** writes its files side by side and leaves those that would not change alone: about 12 ms instead of 60 before the apps reload.
- **The language button** in the bar waits for Hyprland and fcitx5 to announce a switch instead of asking them 2.5 times a second: some 6 wakeups a second instead of 130.

## 0.4.0

### Upgrading from 0.3
- `scripts/update.sh` updates KaikiDE; nothing in your own files has to change. Your desktop keeps its look: whoever chose the stacks layout for notifications starts with the Plain style, everyone else with Kaiki.
- **Telegram** no longer plays its own sound past KaikiDE. A rule "Silent", set so that it would not ring twice, now means no sound at all: `kaiki notify rule org.telegram.desktop sound none` brings its tone back.

### Style
- **Kaiki or Plain:** Settings → Desktop, or `kaiki desktop set --style=kaiki|plain`, chooses the look of the whole shell. Kaiki, the default, puts a small kanji beside the titles of Settings and the keybind board and beside its groups; Plain has none. The apps hub follows the style, and so do the notifications until you choose a layout for them.
- **Notification layout** can be "Follow the style" (`kaiki notify layout follow`), which is also what a reset gives. Changing the layout never changes the style.
- **Marks for your own keybind groups:** `[Games:遊|Steam] Library` in a description puts 遊 beside the group Games.

### Keybinds (`SUPER + /`)
- **The reference is a board:** every bind at once, in columns of groups, or one group by its tab, with only the final key drawn as a cap. A search dims the rest and leaves every row in its place. The window is up to 1040×736 and takes fewer columns on a small screen or with a wide font.
- **Open a keybind's file:** the line at the bottom names the file the selected bind is written in, and `Ctrl+E` or a click opens it in your editor, at the right line where the editor allows it. Files of packs (`hypr/user.d/*.lua`) are now in the Files section of Settings and in `kaiki config files`.
- **Search** finds what the board shows and what people type: `super t`, `shift+super`, `enter`, `/`, `wheel`, `lmb`, media keys, and words typed with the Russian layout on. The best match comes first. `kaiki menu keybinds` searches the same way.
- **Four arrow binds that do the same thing** ("Focus left", "Focus right" and so on) are one row, also in `kaiki menu keybinds` and the terminal UI.
- **Several binds on one key** are all listed and marked "also bound" instead of all but one being dropped; submap, long-press and release binds are marked; a group appears once; binds on digits keep their own descriptions.
- **An undescribed bind of your own** is no longer labelled with KaikiDE's default for that key, and `kaiki menu keybinds` no longer runs that default in its place.
- **The board says** when nothing matches, when kaikid is not running and when it shows the shipped defaults. Long combos are never cut off, the search hint is readable in dark themes, and PgUp, PgDn, Home and End work.

### Settings (`SUPER + SHIFT + W`)
- **One form in every section:** a title at the left and its control in one column at the right, real switches in place of "X: ON" buttons, a flat list of sections, and the reset at the right end of the group it resets. Sounds and Calendar have reset buttons too.
- **You see what you pick:** the position of the desktop clock is chosen on a small screen, by click or with the arrows, and Kaiki and Plain each have a small drawing in the colours of the theme.
- **Plain words:** themes go by their name, "For this theme" and "For every theme" say how far a setting reaches, and no text is smaller than 11 px.
- **`R` resets only the setting in focus.** In Animations, Clock, Fonts and Notifications it used to drop every change of the section. The buttons still reset it all.
- **A second press before anything is deleted:** for removing a font file and for turning off "Keep history on disk", which deletes the saved history. After a font is removed the list keeps its place, so pressing `Delete` twice no longer removes a different file.
- **Glow moved** from Desktop to Notifications as "Talisman glow", the one thing it changes; it shows for talismans in a dark theme. Desktop's "Theme default" no longer resets the glow and the card shape.
- **Fonts:** the list shows each name in the UI font with a sample beside it, so the name of a symbol font can be read, and the selected role has a bar at its left edge, so it no longer looks like the keyboard focus.
- **Wallpapers:** the selected picture has a visible frame, the wallpaper in use carries an "In use" badge and is selected when the section opens, and moving the pointer no longer changes what `Enter` applies.
- **Cursors:** the list keeps its row when the pictures arrive, is as wide as long names need, and a long name no longer runs out of the pane.
- **Status line:** each section shows only its own messages, results disappear after a few seconds, a long error is shown whole, and the Desktop section keeps its key hints while a control has the focus.
- **Without kaikid** one banner says that nothing can be read or changed and the section is dimmed, instead of some sections showing placeholder values as real ones. Animations, Clock and Fonts say when `anim.json`, `overlay.json` or `fonts.json` cannot be read.
- **A change made while the theme is switching** is saved for the theme that was on screen, and the message names that theme.
- **Numbers:** stepping a value back while the last change is being saved is no longer lost, and a digit typed on a number no longer jumps to another section.
- **Letter keys** work while a non-Latin keyboard layout is active.
- **Importing or removing a font, or importing a wallpaper, no longer blocks** the rest of the shell until it is done, and changing a number no longer rereads every font and wallpaper.

### Look of the panels
- **Readable notes:** hints, notes and descriptions in Settings, and the placeholders in the clipboard and calendar panels, reach a contrast of 4.5:1 in the built-in themes and in user themes whose palette allows it.
- **Corner radius:** the buttons, numbers and lists in Settings follow the theme's radius, down to square, and a large radius or border no longer cuts into a panel's title and edges.
- **Small screens and large fonts:** a panel is never larger than the screen, the rows of Files grow with the UI font, and a pane or list in Settings that goes on below the edge shows a thin scroll mark.

### Sound
- **Silent, Mute and Do Not Disturb now silence Telegram.** It used to play its own tone past every rule. KaikiDE now plays the sound an app sends with a notification, so without a rule Telegram rings once, with its own tone, at the volume of `kaiki sound volume`.

### Protocol
- `v1/keybinds.list` also returns `id`, `final_caps`, `search_only`, `file`, `line` and `group_file`; `v1/config.open` takes a `line`.
- `v1/assets.list` also returns `current`, the wallpaper the theme uses.
- `v1/desktop.status` and `v1/desktop.set` have `style`, and `v1/notify.settings` returns `layout_choice` beside the layout in force.

## 0.3.0

### Upgrading from 0.2
- `scripts/update.sh` updates KaikiDE and the files it generates. Your own `hyprland.lua`, keybinds, Waybar and kitty configs are never rewritten, so the new parts below need a line from you. The current starter files are in `configs/defaults/`.
- **Notifications (needed):** remove `hl.exec_cmd("swaync")` from `~/.config/hypr/hyprland.lua`, bind `SUPER + N` to `kaiki notify toggle` in `keybinds/system.lua`, take the `custom/notification` module from the default Waybar config, and uninstall `swaync`. While SwayNC runs, KaikiDE cannot receive notifications.
- **Qt apps:** add `hl.env("QT_QPA_PLATFORMTHEME", "qt6ct")` to `hyprland.lua` if it has no such line.
- **Add-on packs:** to load their Hyprland files, copy the `user.d` block at the end of the default `hyprland.lua`; for their bar buttons, add the `include` line and `group/kaiki-plugins` to your Waybar config.
- **Apps hub:** bind `SUPER + Tab` to `kaiki ui apps`, and put `custom/apps` in place of `tray` in your Waybar config and its `style.css`.
- **Other binds:** `SUPER + Space` runs `kaiki lang next`, `SUPER + SHIFT + C` runs `kaiki ui calendar`, and toggling the split moved to `SUPER + SHIFT + Space`.
- **Calendar:** if your notes were kept in the vault open in Obsidian, pick the vault once with `kaiki calendar set-vault`.
- **Themes for Obsidian, Telegram and Chromium** are off until you switch them on in `targets.json` (see Themes).
- **Scripts:** `kaiki deploy pack` is gone, use `kaiki pack apply`; `install.sh --yes` needs `--with-shell` and `--with-autostart` to touch bash; packs exported by 0.1 no longer apply.

### Login screen
- `kaiki login enable` sets up a graphical login screen (SDDM) that follows your theme, wallpaper and fonts, instead of the text login on TTY1. It shows every `sudo` command first, refuses next to another display manager, never logs in without a password and does not touch the bootloader; `kaiki login disable` undoes it. Off by default, needs the `sddm` package ([`docs/login.md`](docs/login.md)).
- The TTY1 autostart block in `~/.bash_profile` does nothing inside a session started by a display manager. `kaiki deploy apply --with-autostart` updates an existing block.

### Notifications
- KaikiDE has its own notifications and SwayNC is gone. Popups are ofuda talismans that glitch in and burn away (ink in light themes). `SUPER + N` opens the hub, where each app's notifications hang on their own rope. Actions, inline replies, images, and long text that expands and can be copied all work; swipe to the left to dismiss. See `docs/notifications.md`.
- kaikid is the notification daemon and the shell only draws what it keeps, so notifications and their history survive a shell restart, and the Waybar bell works without the shell.
- A notification cannot load remote images or hide where a link goes: pointing at a link shows its real target, and a link to a program or a `.desktop` file opens its folder instead.
- A plain look for the hub: `kaiki notify layout stacks` swaps the talisman board for a narrow drawer with one pile of cards per app that fans out on click, and the popups for plain cards. The card's shape follows the theme: rounded in Kage, chamfered in Yomi, a ledger strip in Shiro. Settings → Notifications → Card shape picks another one per theme. `kaiki notify layout talismans` switches back. The choice is saved in `~/.config/kaiki/notifications.json` and applies at once.
- A System tab in the notification hub lists failed systemd units and `.pacnew` files; a click opens the unit's journal or the diff in a terminal. kaikid announces new ones with a notification (a unit at most once an hour) and needs no pacman hook. System notifications get "terminal": the full text and the journal around that moment.
- Per-app notification rules on the hub's new Rules tab or with `kaiki notify rule <app> mute|popup off|sound <name>`: mute an app, keep its popups off the screen, or give it a sound from the freedesktop theme. Critical notifications break through every rule. `kaiki notify rules` lists them.
- Notifications: the per-app rule sound `silent` (`kaiki notify rule telegram sound silent`, or the Rules tab) plays nothing, so an app that rings on its own, such as Telegram, no longer rings twice.
- The notification history is kept on disk (`~/.local/state/kaiki/notifications.json`): the last 200 notifications from the past 7 days, text only, about 4 KB each. Set `"history": false` in `~/.config/kaiki/notifications.json` to keep it in memory only.
- New `kaiki notify toggle|open|close|clear|dnd`, and `kaiki waybar notify` for the bell, which shows the unread count. Both talk to kaikid.
- Do Not Disturb hides popups but lets critical ones through. It survives a kaikid restart and a reboot: it stays on until you turn it off.
- `kaiki diag health` checks the shell (`qs -c kaiki`) instead of SwayNC, and `kaiki diag reload all` no longer runs `swaync-client` (`reload swaync` still does). `kaiki pack` carries `notifications.json`.

### Sound
- Desktop events make a sound: notifications by urgency, the volume keys, a theme switch, the end of a pomodoro interval, a screenshot, a failed systemd unit and the login. The bundled theme is Shrine (`kaiki-shrine`): suzu bells, wooden clappers and a mokugyo tick, generated by KaikiDE itself and installed as a freedesktop sound theme. `kaiki sound` switches each event on or off, sets the volume (60 by default) or another installed sound theme, and replaces one event's sound with your own file; `kaiki sound off` silences all of it. Do Not Disturb silences everything but critical notifications. See `docs/sound.md`.
- Plugging in or pulling a USB device makes a sound (one for a whole dock, none for built-in devices, none for 3 s after kaikid starts and after waking from sleep), and so do connecting and disconnecting the charger. A draining battery warns at 25% and at 12%, once per discharge; the 12% warning sounds through Do Not Disturb. The charger and battery sounds need `upower`; none of it needs root or a udev rule. Each has its switch, such as `kaiki sound event device-added off`.
- A per-app notification sound now replaces the sound of the notification's urgency, is looked up in the active sound theme first, and follows `kaiki sound volume` and `kaiki sound off`. A sender's `suppress-sound` hint is honoured.
- The default screenshot binds play the shutter sound. A config written before this release keeps its own binds: add `kaiki sound play screen-capture` after `grim` to get it.
- Config packs carry `sounds.json`; a personal sound set with `kaiki sound event <id> file <path> --local` stays in `local.json`, which packs never export.

### Settings
- The configuration hub is now Settings: `kaiki ui settings [section]` opens it, on a named section (`wallpapers`, `animations`, `clock`, `fonts`) or on the one last used. The sections are a column on the left instead of a tab row, in a slightly larger window (900×540), which leaves room for the sections to come. `kaiki ui wallpaper` still works, so existing keybinds and Waybar configs need no change; the default `SUPER + SHIFT + W` bind and the bar's right click now run `kaiki ui settings`. See `docs/settings-hub.md`.
- Every control in Settings (`SUPER + SHIFT + W`) works from the keyboard: the arrows or `hjkl` move a focus ring over the buttons, switches and font lists, `Enter` or `Space` applies, `R` restores the theme default, `/` searches fonts and `Delete` removes a managed font file. Before, Animations, Clock & Overlay and Fonts needed the mouse, and the last row of Animations sat below the fold with no way to reach it; the tab now shows whole. See `docs/settings-hub.md`.
- Settings has a Desktop section (`kaiki ui settings desktop`): the active theme's corner radius, border width, glow, cursor theme and cursor size, each changed and reset (`R`) from the keyboard. The changes are saved per theme in the new `~/.config/kaiki/ui.json`, reach Hyprland, hyprlock, rofi, GTK and the panels at once, and are still there after switching to another theme and back. `kaiki theme ui status|set|reset` does the same from a terminal, and `v1/theme.ui_status` / `v1/theme.ui_set` over `kaiki.sock`. A `ui.json` with a typo is reported and left alone. Config packs carry the file as `wm/ui.json`. `kaiki config explain ui` says which of these values are the theme's and which are yours, and `kaiki config files` lists `ui.json`. See `docs/theme.md`.
- The Desktop section of Settings and the new `kaiki desktop status|set|reset` set when the idle session locks, the screens switch off and the machine suspends (or never), how far a volume or brightness key press moves the level, and how long the on-screen display stays. They are saved in `~/.config/kaiki/desktop.json` and travel in packs as `wm/desktop.json`. The idle times are written to `hypridle.conf`, and `kaiki deploy apply` no longer puts the shipped times back; a `hypridle.conf` you wrote yourself is left alone and shown read-only with an Open button, which opens it in your editor. `kaiki config explain desktop` and `kaiki config files` cover `desktop.json`. A generated `hypridle.conf` you had edited by hand is kept as `hypridle.conf.kaiki-backup` the first time you change an idle time. See `docs/desktop.md`.
- Settings, Desktop: the cursor theme is picked from a list instead of stepped through with `−` and `+`. `Enter` or a click on the Cursor row opens it; every installed theme is shown by its own arrow, pointer, text and wait cursors, the one in use and the theme's default are marked, `↑` `↓` or `j` `k` move, `Enter` picks and `Esc` keeps the current one. The row shows the arrow of the cursor in use. The previews are rendered by kaikid (`v1/theme.cursors`) and cached in `~/.cache/kaiki/cursor-previews/`.
- Settings has a Notifications section (`kaiki ui settings notifications`, or the new gear in the notification hub's header): the hub's layout, whether the history is kept on disk, how long a low and a normal popup stay, how many popups show at once (each a number stepped with `←` `→`, `R` for its default), a Do Not Disturb switch and a link to the per-app rules. The popup numbers are new settings, `"popup": {"low_ms", "normal_ms", "max"}` in `~/.config/kaiki/notifications.json` (4 s, 7 s and 4 as before); `kaiki notify settings [--popup-low=<ms>] [--popup-normal=<ms>] [--popup-max=<n>] [--layout=…] [--history=true|false] [--reset]` prints or changes the same fields. See `docs/notifications.md`.
- Settings has a Sounds section (`kaiki ui settings sounds`): the master switch, the volume, the installed sound themes, and every event with its own switch. `P` plays the focused event's sound, also while it is switched off, and `R` puts the focused setting back to its default. A sound file of your own is shown beside its event, marked "machine-local" when it lives in `local.json`; the hub never changes those files. `kaiki sound play --preview <event>` does the same from the command line, and `kaiki sound --json status` now lists the installed themes. See `docs/sound.md`.
- Settings has a Calendar section (`kaiki ui settings calendar`, or `S` in the calendar panel): where the notes live (`Local` or an Obsidian vault, picking one is still the consent), how long before an event its reminder comes, and the pomodoro focus and break lengths. The reminder lead is the new `reminder_lead_min` in `~/.config/kaiki/calendar.json` (0–120 minutes, 10 by default, `0` leaves only the reminder at the start), also set with `kaiki calendar settings --reminder-lead=<min>`. A `reminder_lead_min` the file gets wrong is reported and the 10-minute default applies; the file is left for you to repair. Changing a pomodoro length there no longer stops a running timer (`kaiki pomodoro preset --keep-timer`). See `docs/calendar.md`.
- Settings, Files: a click on a file opens it in the editor, as `Enter` does; a file that cannot be opened says why in the status line. Each row leads with what the file controls ("Animations", "Fonts per theme") and names its state in words ("your changes", "generated by kaiki — edit desktop.json instead", "broken: …"). Broken files come first; the files that are not created and the built-in templates are folded into two groups at the end. A row whose file has a section of its own has a "Go to section" link (`G`), now also for `sounds.json` and `calendar.json`.
- `kaiki ui --mode=fast settings`, and `kaiki ui settings` without the Quickshell shell, print the commands that change the same settings instead of opening the TUI's theme tab; from a keybind the reason arrives as a desktop notification.
- The settings hub shows where a value comes from: in Animations, Clock & Overlay and Fonts an accent dot marks each setting you changed, and the status line names the source of the focused control, for example `from anim.json (your override for kage) · R: back to theme default`.
- The shell's IPC has `toggleSection`: `qs ipc call kaiki toggleSection settings <section>` opens the hub on a section, switches to it, or closes the hub when it already shows. `toggle` and `open` are unchanged, and the hub's old panel name still works: `toggle wallpaper` and `open wallpaper` open the hub on Wallpapers.
- `kaiki config files --json` and `v1/config.files` carry a `label` for every file and, for a generated one, `edit_instead`.

### Apps hub and shell
- The apps hub replaces the Waybar tray: the bar's `󰀻` button or `SUPER + Tab` opens what runs in the background, with each app's own menu, and the open windows by workspace, to focus, close or switch to. With talismans it is a kamidana shrine shelf (plaques on a rope, torii gates), with stacks a plain filterable list. See `docs/apps.md`.
- Shell surfaces move: a panel that replaces another fades and rises in, hover and selection colours ease; windows and layers appearing are left to Hyprland's animations so nothing moves twice. Durations follow the theme's animation intensity and speed (SUPER + SHIFT + W); `minimal` turns it all off.

### Packs
- The plan of `kaiki pack apply` names every built-in theme target the pack switches on or off for you, and says what `obsidian`, `telegram` and `chromium` write to; `obsidian` edits every vault.
- `kaiki pack apply` records a pack's AUR packages too: `packages/pkg_aur.lst` is merged into `~/.config/kaiki/pkg_aur.lst`, next to `pkg_user.lst`, and `kaiki pack export` carries it (as a version 2 pack). It was only printed before.
- `scripts/install.sh` with no list given installs what `~/.config/kaiki/pkg_user.lst` and `pkg_aur.lst` name; `--only-packages` does that and nothing else, and the report of `kaiki pack apply` names it. A package of these lists that fails to install no longer stops the install, and `scripts/update.sh` does not install them (`--skip-user-packages`). `kaiki` itself still never installs a package.
- Fix: `scripts/install.sh` sent a package group in the list (`fcitx5-im`) to the AUR helper, or skipped it under `--skip-aur`; it goes to `pacman` now. A line that is not a package name is skipped.
- The plan of `kaiki pack apply` warns when a pack's `wm/hypr/user.d/` file binds a key your Hyprland config already binds (`Warning: SUPER+J is already bound in keybinds/windows.lua: …`); `--json` has them as `bind_conflicts`. A static, best-effort check; the pack still applies.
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

### Config
- `kaiki calendar add`, `toggle`, `delete` and `set-vault`, `kaiki desktop set` and `reset`, and `kaiki overlay clock` take `--dry-run`: they print the change and where it would be written, and write nothing.
- `SUPER + Space` switches to the next input language (`kaiki lang next`): xkb layouts and, with fcitx5, its input methods, in the order of the bar's language menu. A config written before this release gets the bind by adding the line from `configs/defaults/hypr/keybinds/system.lua` to `~/.config/hypr/keybinds/system.lua`.
- The 0.1 copies that 0.2 kept after moving your files (`state.json`, `pomodoro.json`, `calendar.json` and `overlay.json` in `~/.cache/kaiki/`, `written.json` in `~/.local/share/kaiki/`) are removed on the first `kaiki` or `kaikid` run, once the new file is in place. Your `targets.yaml` and `local.yaml` in `~/.config/kaiki/` are left alone. A downgrade to 0.1 no longer finds its state.
- Packs exported by 0.1 no longer apply: `kaiki pack apply` refuses a pack with `pack.yaml`, `local.yaml` or `targets.yaml` and names the file to convert to JSON.
- `kaiki config explain [domain[.field]]` says where each setting in force comes from: the value, the layer that set it (`default`, `theme`, `user`, `user-theme`, `local`) and the file to edit. `kaiki config explain overlay.clock.style` answers "why is my clock editorial"; with no argument it lists animations, the clock, fonts, sounds and notifications. Only the fields you changed read as yours, also where a file saves the whole look for a theme. The status replies of `kaiki.sock` carry the same answer as `sources`. Every settings key is now listed on one page, `docs/config.md`, with its values and default, and a list of what is fixed in the code.
- `kaiki config files` lists every file you may edit, by group, with its state: `missing`, `yours`, `broken` (with the parse error), `generated` (with what to change instead), and for templates `built-in` or `overridden`. `kaiki config edit <id>` opens one in `$VISUAL` or `$EDITOR`, and `kaiki config edit --override <template>` first makes your own copy of a built-in template. The settings hub has the same list as its own section, Files (`kaiki ui settings files`): `Enter` opens the file, `Y` copies its path, `G` goes to the section that edits it. Only listed files open; a path is refused.
- The header of the generated `hypridle.conf` no longer says "Safe to edit": the file is rewritten by `kaiki deploy apply` while it keeps its first line, and the header now says so and how to keep your edits.

### Themes
- Theming Obsidian, Telegram Desktop and Chromium is now opt-in: `kaiki theme switch` no longer writes a snippet and `appearance.json` into every Obsidian vault, or theme files for Telegram and Chromium that you must still load by hand. It reports them as `skipped (off in targets.json)`. To switch them back on, put `{"builtin": {"obsidian": true, "telegram": true, "chromium": true}}` into `~/.config/kaiki/targets.json` (an example is in `docs/examples/targets.json`). Files written earlier stay as they are. The same key switches any other built-in target off, for example `"waybar": false`.
- Fix: rofi's error dialog (for example "Failed to execute" from an app whose program is gone) is readable again. Its text used rofi's built-in dark teal instead of the theme's colors; `theme.rasi` now maps rofi's own palette names to the theme, so the next theme switch fixes it on an existing install too.

### Keybinds
- Toggle split direction moved from `SUPER + J` to `SUPER + SHIFT + Space`, next to `SUPER + Space` (input language), which frees `SUPER + J` for add-on packs (the Japanese pack's screen OCR). An existing `keybinds/windows.lua` is yours and keeps its bind.

### Editor
- Neovim is KaikiDE's editor (ADR-0011). `neovim` is now a required package, and `kaiki deploy apply` writes `~/.config/environment.d/50-kaiki-editor.conf` with `EDITOR=nvim` and `VISUAL=nvim`, in effect from the next login. The file is yours once you delete its first line: a file without that line is never overwritten or removed, and it is not written at all when another file in `environment.d` already sets `EDITOR` or `VISUAL`. `kaiki deploy rollback` removes the generated one. To use another editor, set both variables in a later file such as `environment.d/60-editor.conf`.
- `kaiki deploy apply --with-shell`: the `~/.bashrc` block exports `EDITOR` and `VISUAL` as `nvim` when neither is set.
- Fix: with no `$EDITOR` set, the hub's Files section and `kaiki config edit` open a file in Neovim, not with `xdg-open`, which could open a `.conf` file in an office suite. `xdg-open` is used only when no editor or no kitty is installed.
- `kaiki config files` lists `environment.d/50-kaiki-editor.conf` in a new Editor group.

### Install
- `kaiki deploy rollback --all` undoes every install, update and pack, back to before the first one: starter configs, the blocks in `~/.bashrc` and `~/.bash_profile`, and the oh-my-bash that deploy cloned. Files you changed since are kept and listed. It shows the plan and asks first (`--dry-run`, `--yes`). The uninstall steps use it; before, they left most of this behind after an update.
- `kaiki deploy rollback` lists each file it restores, removes or skips, also with `--dry-run`.
- `install.sh --yes` no longer edits `~/.bashrc` and `~/.bash_profile`. An unattended install that wants bash set up or Hyprland started on TTY1 login now needs `--with-shell` and `--with-autostart`; the installer names the flags it left out. An existing setup is not touched.

### Diagnostics
- `kaiki diag health` warns when Hyprland is older than 0.57 (the Lua config will not load), newer than the tested series, or its version cannot be read; `--json` carries `hypr_compat`. A weekly CI job builds `hyprimate` against the Hyprland Arch ships.

### Fixes
- **Security:** a wallpaper's file name can no longer add settings to `hyprlock.conf`. A line break in the name of a file inside a theme or wallpaper pack let `kaiki theme import` put a command on the lock screen. Names with control characters are now refused, and files that already have them are skipped.
- A first install from a TTY or over ssh no longer starts kaikid before there is a desktop. It stayed without Hyprland for the whole first session: an empty window list in the apps hub, and themes that did not apply live. A session started without UWSM restarts a kaikid left over from an earlier one.
- A config file that is a symbolic link, for example into a dotfiles repository, stays a link: KaikiDE writes the file it points to. Before, settings, theme switches and `kaiki deploy apply` replaced the link with a copy. Files a pack puts under `~/.config` still never go through a link.
- `kaiki deploy rollback` no longer deletes or overwrites a `hypridle.conf` you made yours after the install.
- `--with-autostart` on an account without `~/.bash_profile` no longer makes bash stop reading `~/.bash_login` or `~/.profile`: the new file goes on to them, and the plan says it is created. Run `kaiki deploy apply --with-autostart` again to repair a file made by an older version.
- When a line of a KaikiDE block in `~/.bashrc` or `~/.bash_profile` is missing, deploy stops and names the file and line. Before, a second run could delete your own lines.
- `update.sh` finishes an update whose build or install failed or was declined, instead of saying "up to date". `--check` exits 10 then.
- One broken or oddly named file in `~/.config/kaiki/themes` no longer stops every theme: the others keep working, `next` and `prev` skip it, and `kaiki theme list`, `kaiki theme validate` and the theme panel show it with the reason.
- Adding a wallpaper to a built-in theme no longer hides the wallpapers that came with it; your file wins only when the names are equal.
- `kaiki theme delete` and the theme panel can remove your copy of a built-in theme, such as one made with `import --force`; the built-in theme is then back in effect.
- The plan of `kaiki pack apply` says `replace` for every existing file it will overwrite with different content, also in an `additive` module. It lists every theme target a pack brings in `targets.json`: the file each theme switch writes and the command it runs. A pack whose `targets.json` does not parse is refused.
- A pack with a control character in any file name is refused before its plan is printed, so a name cannot hide lines of the plan.
- `&amp;` and `&lt;` in notifications show as `&` and `<`. Window titles, clipboard entries, tasks, tray items and notification titles that contain HTML tags are shown as they are, not formatted.
- Checking off or deleting a calendar task never changes a different line. When the note changed since it was listed (an edit in Obsidian, a sync), kaiki leaves it alone, says so and reads the day again. `kaiki calendar toggle` and `delete` take `--line=<text>` for the same check in scripts.
- Notes in an Obsidian vault follow the date format of its Daily Notes plugin (`DD.MM.YYYY`, `YYYY/MM/YYYY-MM-DD`, `[Daily] YYYY-MM-DD`) instead of making `YYYY-MM-DD.md` files next to Obsidian's own. `YYYY-MM-DD.md` notes kaiki already made stay in use; `docs/calendar.md` lists the supported tokens.
- The keybinds reference lists every bind except the `XF86` hardware keys and those marked `[Hidden]`. Screenshots, the power menu, the clipboard history and the reference itself were missing, and so was any bind of yours with a word like "clip" or "audio" in it.
- When kaikid restarts, an open panel no longer stays stuck on "Applying…". It says that kaikid went away and reads its data again once kaikid is back.
- In the theme selector, `Esc` takes back the "Del?" question instead of closing the panel, and a double click on ✕ no longer deletes a theme.
- A panel closed with the window-close keybind opens again at the first `kaiki ui <panel>` or key press.
- Wallpapers with `#`, `?` or `%` in their name have a thumbnail.
- `kaiki theme wallpaper` (scrolling on the bar, `SUPER + SHIFT + Up/Down`) goes through kaikid: it no longer collides with a theme switch, and open panels follow the change.
- Fast wallpaper changes no longer leave `.kaiki-backup` copies of files KaikiDE generated itself.
- A damaged `state.json` is kept as `state.json.kaiki-backup` instead of being overwritten with every theme's wallpaper choice lost.
- Deleting a theme keeps a font it brought while another theme still uses it.
- When a font or look change is saved but an app's config cannot be updated, for example because of a mistake in `targets.json`, the message says the change is saved.
- `kaiki theme import` takes archives made by `git archive` and the source downloads of GitHub and GitLab.
- `update.sh --rebuild` and a second build of an edited checkout install the new package; pacman skipped it as the same version.
- A click on the CPU, memory or temperature cell of the bar opens htop when Mission Center is not installed; it did nothing before. `htop` is now installed with KaikiDE. An existing Waybar config is left as it is.
- The starter `kitty.conf` opens its control socket in your runtime directory instead of `/tmp`. An existing `kitty.conf` keeps working, and KaikiDE only talks to sockets you own.
- The Wi-Fi menu recognises saved networks whose NetworkManager profile has another name ("Home 1"), and can disconnect from them.
- The password of a new Wi-Fi network is no longer visible to other users in the process list, and a mistyped one is forgotten, so the menu asks again.
- `kaiki diag logs waybar|swaync|fcitx5|kaikid` shows that program's own log, oldest line first, instead of any line that mentions its name.
- Changing a task leaves the rest of the daily note untouched: mixed line endings stay, and no final newline is added.
- kaikid keeps following its settings and the daily notes after their folder is deleted, restored or replaced.
- The volume key stops at 100%. A volume set higher elsewhere can still be stepped down.
- Changing the wallpaper leaves `hyprlock.conf`, rofi's theme and the login screen alone when their targets are off in `targets.json`.
- The screen turns off when idle again: `hypridle.conf` called `hyprctl dispatch dpms` in the syntax from before Hyprland's Lua config, which fails. `kaiki deploy apply` updates a generated file.
- A `#` in a wallpaper's path no longer cuts it short on the lock screen.
- The default `hyprland.lua` sets `QT_QPA_PLATFORMTHEME=qt6ct`. Without it Qt apps ignored the colors, fonts and icons the theme writes for them, and the shell had no icon theme. An existing `hyprland.lua` is yours and stays as it is: add `hl.env("QT_QPA_PLATFORMTHEME", "qt6ct")` if it has no such line.
- The corner radius and border width of the Desktop section reach Hyprland's windows: `animations.lua` no longer sets a rounding of 12 on top of the theme's, and `theme.lua` applies both values itself. A `border_size` or `rounding` hard-coded in your own `hyprland.lua` after `theme.lua` still wins; remove it to follow the theme. Run `kaiki deploy apply` (or `kaiki theme switch` and `kaiki anim apply`) once to regenerate both files.
- The calendar no longer writes into an Obsidian vault unasked. Notes go to its own `Local` folder until you pick a vault in the panel's "Vault:" row (now `Local` plus one "Obsidian: <name>" entry per vault) or with `kaiki calendar set-vault`; the choice is the new setting `~/.config/kaiki/calendar.json` (`{"source": "local" | "obsidian"}`). A vault you picked by name before stays selected. If you relied on the vault open in Obsidian being used on its own, pick it once.
- `SUPER + SHIFT + C` opens the calendar panel, as its description says; it used to open today's note in Obsidian. A config written before this release keeps its bind: change `kaiki calendar open` to `kaiki ui calendar` in `~/.config/hypr/keybinds/kaiki.lua`.
- `kaiki calendar open` (right click on the clock) works without Obsidian: a `Local` note opens as a file, and a day without a note opens the calendar panel instead of failing on an `obsidian://` link nothing handles.
- `Esc` in the hub's font search leaves the search field; it used to close the whole hub and drop the filter.
- Two quick clicks in the hub's Animations or Clock tab no longer lose the first one: the hub sends only the setting you changed, and `v1/anim.set` and `v1/overlay.set` merge it into the file instead of replacing the whole config (a request with every field still works).
- A `fonts.json` with a typo is reported as an error and left alone; before, the next font change replaced it with one theme's entry and the overrides of every other theme were lost. `anim.json` and `overlay.json` are treated the same way.
- kaikid rereads `overlay.json` before each write, so an edit made by hand is no longer undone by the next theme switch or `kaiki overlay toggle`. A deleted file is forgotten instead of being written back, and a theme switch that has to skip a broken `overlay.json` or `anim.json` says so in kaikid's log.
- `kaiki anim set` writes through kaikid when it runs, like `kaiki overlay` and `kaiki theme fonts`: the open hub shows the change, also with `--no-apply`.
- Two applies in the same millisecond (a pack right after a deploy, say) no longer share one rollback snapshot, where the second overwrote the first one's backup.
- rofi no longer paints every second row cream with unreadable text: its built-in row colours now follow the theme.
- Whether the desktop clock shows is one setting for all themes, so a clock hidden with `kaiki overlay toggle clock` stays hidden when the theme changes. Its style, position and size stay per theme.
- The desktop clock wakes once a minute in the styles without seconds.

### Removed
- The theme fields `wallpaper_dir` and `emblem`, which never did anything, are gone from the docs and from exports. Themes that have them still load.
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
