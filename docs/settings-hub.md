# Settings hub (`shell/SettingsHub.qml`, `shell/Setting*.qml`, `shell/*Tab.qml`, `shell/Font*Row.qml`, `shell/FileRow.qml`)

`SUPER + SHIFT + W` (`kaiki ui settings`) opens the hub: wallpapers, animations, the desktop clock, fonts, the desktop's look, notifications, sounds, the calendar, and the list of files you can edit. It only shows what kaikid reports and sends each change as a patch over `kaiki.sock` (see [`protocol.md`](protocol.md#settings-writes-are-patches)); the files it changes are described in [`theme.md`](theme.md), [`anim.md`](anim.md), [`overlay.md`](overlay.md), [`notifications.md`](notifications.md#settings), [`calendar.md`](calendar.md#settings) and [`desktop.md`](desktop.md).

The Desktop section starts with the style of the shell, Kaiki or Plain, for every theme ([`desktop.md`](desktop.md#style)); while a notification layout decides it, the heading says so. A `StyleMark.qml` beside a title shows only in Kaiki. Then comes the look of the active theme: corner radius, border width, cursor theme and cursor size, saved per theme in `ui.json` ([`theme.md`](theme.md#per-theme-look-uijson)). A changed number shows the theme's own value beside it as its default. The file's other two fields, the shape of a notification card (`layout`) and the talisman glow (`glow_intensity`), are set in the Notifications section; **Theme default** here leaves them alone. The cursor theme is picked from a list that shows each installed theme by its own arrow, pointer, text and wait cursors ([`theme.md`](theme.md#cursor-previews)); the row shows the arrow of the one in use. A number is sent a moment after its last step, as one patch, because each change reloads Hyprland.

Below it are the settings that belong to no theme, saved in `desktop.json` ([`desktop.md`](desktop.md)): the idle times before the session locks, the screens switch off and the machine suspends, the size of a volume and a brightness key press, and how long the on-screen display stays. When `hypridle.conf` is your own file, the idle rows are read-only and an **Open** button asks kaikid to open it in your editor (`v1/config.open` with the file's id, as the Files section does).

## Opening it

```sh
kaiki ui settings              # toggle the hub; it opens on the section last used
kaiki ui settings animations   # open on a section: wallpapers, animations, clock, fonts, desktop, notifications, sounds, calendar, files
kaiki ui wallpaper             # the older name of `kaiki ui settings wallpapers`
```

- **A section's command toggles too.** `kaiki ui settings fonts` opens the hub on Fonts, switches an open hub to Fonts, and closes a hub that already shows Fonts, so a keybind for one section behaves like any other panel's.
- **The section last used** is kept by the shell while it runs; a fresh shell starts on Wallpapers. A name the CLI does not know is refused with the list of sections.
- **Shell IPC.** `qs ipc call kaiki toggle settings` and `open settings` work as for every panel and use the section last used. `qs ipc call kaiki toggleSection settings <section>` is what a section's command runs: it opens the hub on the section, switches an open hub to it, and closes a hub that already shows it. It is a function of its own because Quickshell refuses a call with the wrong number of arguments, so `toggle` and `open` keep their one.
- **The old IPC name.** The hub was the panel `wallpaper`. `toggle wallpaper` and `open wallpaper` still work and mean the hub on Wallpapers (`toggle wallpaper` is `toggleSection settings wallpapers`), so a keybind or script that calls the shell directly needs no change. `current` answers `settings` for the hub, never `wallpaper`.
- **Without the panel.** `--mode=fast` has no settings TUI, and without the Quickshell shell the hub cannot open. Both print the commands that change the same settings, section by section. When neither the output nor the error stream is a terminal (a keybind), the reason is also sent as a desktop notification through `notify-send`, if it is installed. The first exits 0, the second 1.

## One form

Every section is laid out the same way, so a control is found by its place:

- **A row per single value** (`SettingRow.qml`): the title at the left, the control at the right edge, at most 520 px wide. The dot of a changed setting, its default and a note take room on the title's side, so the buttons never move.
- **On/off is a switch** with the word On or Off beside it. Buttons in a line are always "one of these", and the accent fill means "this one is chosen"; the current section in the column is a quiet slip with an `accent2` edge instead.
- **A group's heading carries its reset** at the right end of the line: **Theme default** for values saved per theme, **Defaults** for the ones every theme shares. It is dimmed and does nothing while the group has no change of yours. The note beside the title says which of the two it is.
- **No text is smaller than 11 px,** and every key in the status line has a verb.

## Files

- **`SettingsHub.qml`:** the column of sections, the status line and nothing about any one section. Its sections are the children of one item; each names itself with a string `sectionId`, and the column, the digit keys and `Tab` are derived from that list. Adding a section is one new file, one entry here and its name in `uiSettingsSections()` (`internal/app/ui_settings_cmd.go`), which a test compares, in order, with the sections this file lists. The section that shows is `settingsSection` of `shell.qml`, not the hub's own state: the hub is unloaded when it closes. The status line keeps one message per section and shows the current section's own: a result goes after a few seconds, an error stays until the section's next message, wraps, and has the line to itself. Without a message it names the source of the focused control, beside the keys that work there; two texts that do not fit side by side take a line each. While kaikid is not running, one banner says so above every section, the section is dimmed and no messages are kept, so a section carries no such text itself.
- **`SettingsSection.qml`:** what every section is built on. It owns the keyboard navigation (below) and gives a section its `hint` for the status line, `capturesKeys` for a text field, `listOpen` for an open list, `handleKey()` for the tab's own keys and the `statusMessage` signal.
- **`SettingScrollMark.qml`:** the thin mark at the right edge of a pane or list whose content overflows. `SettingsSection` adds one to every `Flickable` of a section when the section is created; one created later (inside a `Loader`) needs its own.
- **`WallpapersTab.qml`, `AnimationsTab.qml`, `ClockTab.qml`, `FontsTab.qml`, `DesktopTab.qml`, `NotificationsTab.qml`:** one section each, with its RPC calls. Notifications reads its values, their ranges and the defaults from `v1/notify.settings` each time it shows, so an edit of the file by hand is there on reopening. Its layout can follow the style, and the heading then says what that gives now. Its last group belongs to the theme: it is read from `ui.json` with `v1/theme.ui_status` and written with `v1/theme.ui_set` as the Desktop rows are, and carries the same mark and source hint. With the `stacks` layout it is **Card shape** (`glass`, `ledger`, `shrine`, the `layout` field), with `talismans` in a dark theme it is **Talisman glow** (`glow_intensity`); each shows only while something draws it ([`notifications.md`](notifications.md#layout)). Its link to the per-app rules closes the hub and opens the notification hub on Rules, whose header has a gear that leads back. The Desktop section's rows live in **`DesktopLook.qml`** (the per-theme look, `v1/theme.ui_status` and `v1/theme.ui_set`) and **`DesktopSystem.qml`** (idle times and the volume and brightness keys, `v1/desktop.status` and `v1/desktop.set`).
- **`SoundsTab.qml`, `SoundEventRow.qml`:** the Sounds section and a row of its event list: the master switch, the volume, the installed sound themes, and every event with its switch and a preview. An event's own sound file is shown with where it comes from ("machine-local" for `local.json`) and is changed with `kaiki sound event <id> file`, not here; `local.json` is never written by the hub. The section follows the `sound` topic, so a change from the command line shows in an open hub, and a `sounds.json` that does not parse is named above the controls.
- **`SettingRow.qml`:** the row described above, which `SettingStepper`, `SettingToggle` and `SettingDropdown` fill with their control.
- **`SettingStepper.qml`:** a number setting, in Desktop, Notifications, Sounds and Calendar. It is one focus stop that steps its value, and it reports a change once the stepping pauses, so holding a key is one write. Until a write is answered a new step is compared with the value sent, so stepping back at once is sent too. A list is stepped through by its index (the idle times of Desktop). Like the buttons it names its field with `sourceKey` and carries the mark of a setting the user changed.
- **`SettingDropdown.qml`:** a setting picked from a list with pictures, the cursor theme of Desktop. The row is one focus stop that shows the value and its first picture; `Enter`, `Space` or a click opens the list. The list is drawn over the section (`popupHost`), not inside the pane that scrolls and clips the row: whole below the row or above it when there is room, otherwise on the side with more room, scrolling. While it is open it has the keyboard and uses every key, so the section's arrows and the hub's `Tab` and digits wait; it closes with nothing changed on `Esc`, a click beside it, a switch of section, or when the window loses the keyboard. The pointer selects a row only when it moves, and no row is applied until it is picked. An option is `{ id, label, images, note }`; the option equal to `defaultValue` is marked `default`.
- **`SettingButton.qml`:** the one button: a choice or an action. **`SettingChoice.qml`** is a setting with a fixed set of values, a row of buttons whose values are string ids. An id without a label is written as words (`power-saver` as "Power saver"). Two settings are drawn instead: **`ClockPlaces.qml`** is the position of the clock, picked on a small screen with the chosen place named beside it, and **`StyleCards.qml`** is the style of the shell, a card with a drawing for each. Every place and card is a focus stop, so the arrows move between them the way they lie, and the drawings use only the theme's own colours, fonts and corners. **`SettingToggle.qml`** is an on/off setting, drawn by **`SettingSwitch.qml`**, which the event rows of Sounds use too. **`SettingHeading.qml`** is the title of a group or, with `sub`, of one setting, with a note and the group's reset. **`SettingList.qml`** is a list that is one focus stop and moves its own current row; `showRowAtTop()` scrolls a row to the top, for one that has just unfolded what follows it. **`SettingFocusRing.qml`** is the focus mark the buttons and list rows share. **`SettingSourceDot.qml`** is the mark of a setting the user changed.
- **`FontFamilyRow.qml`, `FontFileRow.qml`, `FileRow.qml`:** the rows of the Fonts section's two lists and of the Files list. A family's name is written in the UI font with a sample in its own beside it: a font of ornaments draws ornaments for letters, and fontconfig cannot tell it from a text font.
- **`FilesTab.qml`:** the Files section. It changes no setting: it lists the files of `v1/config.files` and asks kaikid to open one with `v1/config.open`, which takes the file's id and never a path ([`config.md`](config.md#files-you-can-edit)). The list is read again each time the section shows.
  - **A row** leads with what the file controls (the `label`), then its name and purpose, and names the state in words: "your changes", "generated by kaiki — edit desktop.json instead", "broken: …" with the error, "not created — defaults apply", "built-in template".
  - **A click or `Enter` opens the file.** A file that cannot be opened (not created, a built-in template, no editor) says why in the status line; nothing is created. The status line also carries what to know about a file that did open: the whole parse error, or what to change instead of a generated file.
  - **The order.** Broken files come first, under "Needs fixing"; then the files on disk, by group. The files that are not created and the built-in templates are two folded groups at the end, since nothing in them can be opened; a click or `Enter` on a group's header unfolds it.
  - **"Go to section"** on a row is the mouse's `G`: it shows the hub section that edits the file.
- **`CalendarTab.qml`:** the Calendar section: where the notes live (picking an Obsidian vault here is the consent [`calendar.md`](calendar.md#where-the-notes-live) describes), the reminder lead and the pomodoro lengths. It reads `v1/calendar.settings` each time it shows, so a hand edit of `calendar.json` appears on reopening; a reminder lead the file gets wrong is named above the rows and that row is off, and while the file does not parse every number row is off and the status line names the error.

Wallpapers and Fonts read their lists only while they show, since each costs kaikid a pass over every picture or font. The wallpaper in use (`current` of `v1/assets.list`) carries an **In use** badge and is selected when the section opens; the frame marks the selection, and the pointer alone does not move it. The calls that take seconds (importing and deleting fonts, importing wallpapers) go over a second connection that `KaikiClient` opens for them, because kaikid answers one connection's calls in order.

Notes and hints use `kaiki.noteColor`: the theme's `muted`, moved towards its text colours until it has a contrast of 4.5:1 on all three backgrounds. `muted` itself is for decoration. A part's corners are `kaiki.corner(max)`, the theme's radius up to what suits the part, so a square theme has square controls.

Every colour and font comes from the theme through the `kaiki` client, which the shell passes when it creates the panel; the components declare it `required` and carry no fallback values.

## Where a value comes from

Animations, Clock & Overlay, Fonts and Desktop show what `kaiki config explain` prints ([`config.md`](config.md#layers)), from the `sources` of the status replies:

- **One accent dot** marks a setting whose value comes from your own file: the layer is `user`, `user-theme` or `local`. A setting that still has the theme's value or the built-in default carries no mark, so a hub with no overrides looks as it did.
- **The status line names the source of the focused control**, beside the key hint: `from anim.json (your override for kage) · R: back to theme default`, `from overlay.json (yours, for every theme)`, `from theme kage (built-in)`, `built-in default`. With the focus on nothing that has a source, only the key hint shows.
- **Only what you changed is marked.** `anim.json` and `overlay.json` keep one entry per theme, and a change writes every field of the look into it; a field still counts as yours only when its value differs from what the theme and the defaults give. Change the speed and the speed alone carries the dot; set it back to the theme's value and the dot is gone. `R` removes the whole entry.

A section sets `sources` (field name to `{layer, file, theme}`); a control names its field with `sourceKey`, and a heading, a captioned choice, a button or a number shows the dot when `overridden` is set, usually to `overridden("<field>")` of the section. `SettingsSection` finds the focused control's `sourceKey` and words the hint. The sources arrive only with a status reply: the client asks for the status again after each `anim`, `overlay` and `theme` event, and the Fonts section gets them with every reply of its own calls.

## Keyboard

Every control works without a mouse.

| Key | Does |
|---|---|
| `1`–`9`, `Tab`, `Shift + Tab` | switch sections: a digit jumps to the section with that number in the column, except while a number has the focus |
| arrows or `h` `j` `k` `l` | move the focus ring; in Wallpapers, move the selection in the grid |
| `Enter`, `Space` | press the focused button, apply the focused font or the selected wallpaper; in Files, open the focused file in the editor, or fold and unfold a group |
| `R` | the setting the focus is on, and only that one, back to the theme's own value or the default (in the font list: the font of the selected role); the reset buttons cover a whole section or group; reload the list, in Files |
| `Y` | in Files, copy the focused file's path |
| `G` | in Files, go to the section that edits the focused file (Animations, Clock & Overlay, Fonts, Desktop, Notifications, Sounds, Calendar) |
| `←` `→` or `h` `l` on a number | step it; with `Shift` in larger steps; `R` puts the focused number back to its default |
| `Enter` on the cursor row | open the list of cursor themes: `↑` `↓` or `j` `k` move, `Home` `End` `PgUp` `PgDn` jump, `Enter` picks and closes, `Esc` closes and keeps the current one |
| `P` | in Sounds, play the focused event's sound; `R` there puts the focused switch, theme or event back to its default |
| `I` | import, in Wallpapers and Fonts |
| `[`, `]` | previous and next wallpaper |
| `/` | type in the font search; `Enter` or `Esc` leaves the field for the list, `↑` and `↓` move the focus off it |
| `Delete` | remove the focused managed font file |
| `Esc` | leave the search field or close the open list, otherwise close the hub |

The arrows move the focus and `Enter` applies: a change to the animations reloads Hyprland, so passing over a value must not set it.

A section does not list its controls for the keyboard. `SettingsSection` finds the visible items that carry `settingFocusable: true`, groups them into lines by where they are on screen, and moves along a line or to the nearest item of the next one; a pane that scrolls follows the focus. A list (`SettingList`) moves its own current row; at its first or last row the key goes back to the section. While the search field has the keyboard, the hub leaves `Tab` and the digits alone, a section's letter keys are text, and `←` or `→` at an end of the text stay in the field. The keys are plain: with `Ctrl`, `Alt` or `Super` held, a section does nothing.

The letters work by their place on the keyboard while a layout without Latin letters (Russian) is active: `kaiki.shortcutKey(event)` turns such a letter into the Latin one on the same key, by the XKB keycode in `nativeScanCode`. A section's `handleKey()` gets the key already translated; a control with its own `Keys` handler must call it. `/` has no such stand-in.

The Animations section is spaced to show whole in the hub's window, so nothing waits below a fold; its pane still scrolls, and follows the focus, when the UI font has taller lines.

The window closes on an `Escape` shortcut, and a shortcut wins over a key handler. The search field therefore claims `Escape` in `Keys.onShortcutOverride`, and so does the open list of `SettingDropdown`; any text field or popup added to the hub must do the same.
