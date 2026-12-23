# Settings hub (`shell/SettingsHub.qml`, `shell/Setting*.qml`, `shell/*Tab.qml`, `shell/Font*Row.qml`)

`SUPER + SHIFT + W` (`kaiki ui settings`) opens the hub: wallpapers, animations, the desktop clock and watermark, and fonts. It only shows what kaikid reports and sends each change as a patch over `kaiki.sock` (see [`protocol.md`](protocol.md#settings-writes-are-patches)); the files it changes are described in [`theme.md`](theme.md), [`anim.md`](anim.md) and [`overlay.md`](overlay.md).

## Opening it

```sh
kaiki ui settings              # toggle the hub; it opens on the section last used
kaiki ui settings animations   # open on a section: wallpapers, animations, clock, fonts
kaiki ui wallpaper             # the older name of `kaiki ui settings wallpapers`
```

- **A section's command toggles too.** `kaiki ui settings fonts` opens the hub on Fonts, switches an open hub to Fonts, and closes a hub that already shows Fonts, so a keybind for one section behaves like any other panel's.
- **The section last used** is kept by the shell while it runs; a fresh shell starts on Wallpapers. A name the CLI does not know is refused with the list of sections.
- **Shell IPC.** `qs ipc call kaiki toggle settings` and `qs ipc call kaiki open settings <section>`; `open` takes the section for every panel and an empty one (`open theme ""`) just opens the panel.
- **Without the panel.** `--mode=fast` has no settings TUI, and without the Quickshell shell the hub cannot open. Both print the commands that change the same settings, section by section; when nobody reads the output (a keybind), the reason is also sent as a desktop notification. The first exits 0, the second 1.

## Files

- **`SettingsHub.qml`:** the column of sections, the status line and nothing about any one section. Its sections are the children of one item; each names itself with a string `sectionId`, and the column, the digit keys and `Tab` are derived from that list. Adding a section is one new file, one entry here and its name in `uiSettingsSections()` (`internal/app/ui_settings_cmd.go`), which a test compares with the tab files. The section that shows is `settingsSection` of `shell.qml`, not the hub's own state: the hub is unloaded when it closes. In the status line the last action's result comes first: a long message, an error above all, is shown whole and the key hint is cut short instead.
- **`SettingsSection.qml`:** what every section is built on. It owns the keyboard navigation (below) and gives a section its `hint` for the status line, `capturesKeys` for a text field, `handleKey()` for the tab's own keys and the `statusMessage` signal.
- **`WallpapersTab.qml`, `AnimationsTab.qml`, `ClockTab.qml`, `FontsTab.qml`:** one section each, with its RPC calls.
- **`SettingButton.qml`:** the one button: a section, a choice, an action. **`SettingChoice.qml`** is a setting with a fixed set of values, a row of buttons whose values are string ids. **`SettingToggle.qml`** is an on/off setting. **`SettingHeading.qml`** is a setting's title with a note. **`SettingList.qml`** is a list that is one focus stop and moves its own current row. **`SettingFocusRing.qml`** is the focus mark the buttons and list rows share.
- **`FontFamilyRow.qml`, `FontFileRow.qml`:** the rows of the Fonts section's two lists.

Every colour and font comes from the theme through the `kaiki` client, which the shell passes when it creates the panel; the components declare it `required` and carry no fallback values.

## Keyboard

Every control works without a mouse.

| Key | Does |
|---|---|
| `1`–`9`, `Tab`, `Shift + Tab` | switch sections: a digit jumps to the section with that number in the column |
| arrows or `h` `j` `k` `l` | move the focus ring; in Wallpapers, move the selection in the grid |
| `Enter`, `Space` | press the focused button, apply the focused font or the selected wallpaper |
| `R` | Theme Default, in Animations, Clock & Overlay and Fonts |
| `I` | import, in Wallpapers and Fonts |
| `[`, `]` | previous and next wallpaper |
| `/` | type in the font search; `Enter` or `Esc` leaves the field for the list, `↑` and `↓` move the focus off it |
| `Delete` | remove the focused managed font file |
| `Esc` | leave the search field, otherwise close the hub |

The arrows move the focus and `Enter` applies: a change to the animations reloads Hyprland, so passing over a value must not set it.

A section does not list its controls for the keyboard. `SettingsSection` finds the visible items that carry `settingFocusable: true`, groups them into lines by where they are on screen, and moves along a line or to the nearest item of the next one; a pane that scrolls follows the focus. A list (`SettingList`) moves its own current row; at its first or last row the key goes back to the section. While the search field has the keyboard, the hub leaves `Tab` and the digits alone, a section's letter keys are text, and `←` or `→` at an end of the text stay in the field. The keys are plain: with `Ctrl`, `Alt` or `Super` held, a section does nothing.

The Animations section is spaced to show whole in the hub's window, so nothing waits below a fold; its pane still scrolls, and follows the focus, when the UI font has taller lines.

The window closes on an `Escape` shortcut, and a shortcut wins over a key handler. The search field therefore claims `Escape` in `Keys.onShortcutOverride`; any text field added to the hub must do the same.
