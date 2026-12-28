# Panels

The windows of the shell outside the settings hub ([`settings-hub.md`](settings-hub.md)). A panel is one QML file in `shell/`, named by the registry of parts; `shell.qml` loads it into `PanelFrame.qml` with `kaiki` and `shellRoot` set.

## Shared parts

A panel is built from these, and takes colours, fonts, corners and durations from `kaiki` (`KaikiClient.qml`) alone, so every theme reaches all of it.

- **`PanelFrame.qml`:** the card with the title, the theme's name and the close button.
- **`PanelField.qml`:** a text field. `claimsEscape` gives it the `Esc` that would close the window, for a text half typed.
- **`PanelRow.qml`:** a row of a list. The current row carries the focus ring, also while a search field above has the keyboard. `on` fills the one in force with the accent.
- **`PanelCross.qml`:** the ✕ that removes a row, with a word in its place while it asks.
- **`PanelStatus.qml`:** the line at the foot: what just happened, or the keys.
- **`SettingButton.qml`, `SettingList.qml`, `SettingFocusRing.qml`, `SettingScrollMark.qml`:** shared with the settings hub. A button in a panel sets `activeFocusOnTab`; one that takes something away for good sets `danger`.

Rules for a panel:

- Everything the mouse can do, the keyboard can too, and the status line names the keys.
- What cannot be undone is asked first (all but a single clipboard entry), and `Esc` takes the question back before it closes the panel. The rest of a double click, or a key held down, is no answer.
- A failure is said on the status line. A panel never closes as if it had worked.

## Keys

| Panel | Keys |
|---|---|
| Clipboard | `↑` `↓` select, `PageUp` `PageDown` a page, `Enter` copy, `Shift + Delete` delete the entry, `Tab` to Wipe, `Esc` close; anything else filters |
| Calendar | Month: arrows or `H` `J` `K` `L` the day, `Enter` to the day's tasks. Tasks: `↑` `↓` select, `Enter` or `Space` done or not, `Delete` twice delete. Anywhere but in a field: `[` `]` the month, `T` today, `A` add, `Space` the timer (on the month), `S` settings, `Tab` next, `Esc` close. In a field `Enter` adds and `Esc` goes back to the month |
| Theme | `↑` `↓` select, `Enter` or `Space` apply, `←` `→` the previous and the next theme at once, `Delete` twice delete one of your own, `I` import, `E` export, `Tab` next, `Esc` close |
