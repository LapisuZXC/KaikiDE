# Configuration hub (`shell/WallpaperPanel.qml`, `shell/Setting*.qml`, `shell/*Tab.qml`, `shell/Font*Row.qml`)

`SUPER + SHIFT + W` (`kaiki ui wallpaper`) opens the hub: wallpapers, animations, the desktop clock and watermark, and fonts. It only shows what kaikid reports and sends each change as a patch over `kaiki.sock` (see [`protocol.md`](protocol.md#settings-writes-are-patches)); the files it changes are described in [`theme.md`](theme.md), [`anim.md`](anim.md) and [`overlay.md`](overlay.md).

## Files

- **`WallpaperPanel.qml`:** the tab bar, the status line and nothing about any one tab. Its tabs are the children of one item; each names itself with a string `sectionId`, and the tab bar, the digit keys and `Tab` are derived from that list. Adding a tab is one new file and one entry here. In the status line the last action's result comes first: a long message, an error above all, is shown whole and the key hint is cut short instead.
- **`SettingsSection.qml`:** what every tab is built on. It owns the keyboard navigation (below) and gives a tab its `hint` for the status line, `capturesKeys` for a text field, `handleKey()` for the tab's own keys and the `statusMessage` signal.
- **`WallpapersTab.qml`, `AnimationsTab.qml`, `ClockTab.qml`, `FontsTab.qml`:** one tab each, with its RPC calls.
- **`SettingButton.qml`:** the one button: a tab, a choice, an action. **`SettingChoice.qml`** is a setting with a fixed set of values, a row of buttons whose values are string ids. **`SettingToggle.qml`** is an on/off setting. **`SettingHeading.qml`** is a setting's title with a note. **`SettingList.qml`** is a list that is one focus stop and moves its own current row. **`SettingFocusRing.qml`** is the focus mark the buttons and list rows share.
- **`FontFamilyRow.qml`, `FontFileRow.qml`:** the rows of the Fonts tab's two lists.

Every colour and font comes from the theme through the `kaiki` client, which the shell passes when it creates the panel; the components declare it `required` and carry no fallback values.

## Keyboard

Every control works without a mouse.

| Key | Does |
|---|---|
| `1`–`4`, `Tab`, `Shift + Tab` | switch tabs |
| arrows or `h` `j` `k` `l` | move the focus ring; in Wallpapers, move the selection in the grid |
| `Enter`, `Space` | press the focused button, apply the focused font or the selected wallpaper |
| `R` | Theme Default, in Animations, Clock & Overlay and Fonts |
| `I` | import, in Wallpapers and Fonts |
| `[`, `]` | previous and next wallpaper |
| `/` | type in the font search; `Enter` or `Esc` leaves the field for the list, `↑` and `↓` move the focus off it |
| `Delete` | remove the focused managed font file |
| `Esc` | leave the search field, otherwise close the hub |

The arrows move the focus and `Enter` applies: a change to the animations reloads Hyprland, so passing over a value must not set it.

A tab does not list its controls for the keyboard. `SettingsSection` finds the visible items that carry `settingFocusable: true`, groups them into lines by where they are on screen, and moves along a line or to the nearest item of the next one; a pane that scrolls follows the focus. A list (`SettingList`) moves its own current row; at its first or last row the key goes back to the section. While the search field has the keyboard, the hub leaves `Tab` and the digits alone, a tab's letter keys are text, and `←` or `→` at an end of the text stay in the field. The keys are plain: with `Ctrl`, `Alt` or `Super` held, a section does nothing.

The Animations tab is spaced to show whole in the hub's window, so nothing waits below a fold; its pane still scrolls, and follows the focus, when the UI font has taller lines.

The window closes on an `Escape` shortcut, and a shortcut wins over a key handler. The search field therefore claims `Escape` in `Keys.onShortcutOverride`; any text field added to the hub must do the same.
