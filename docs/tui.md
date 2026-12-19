# Keyboard TUI (`internal/tui`)

`internal/tui` implements the keyboard control panel of KaikiDE — the **`fast` UI mode** ([ADR-0004](adr/0004-rice-first-priorities.md)) — and the interactive picker (`--picker=tui`) on top of `bubbletea`, `bubbles`, and `lipgloss`, with no CGO.

## Architecture and dependency isolation

```mermaid
flowchart LR
    CLI["kaiki tui [mode]"] --> MODEL["tui.Model (tea.Model)"]
    MENU["kaiki menu --picker=tui"] --> PICK["tui.Picker (menu.Picker)"]
    MODEL -->|Backend| LIVE["tui.LiveBackend"]
    LIVE -->|JSON-RPC + pub-sub| SOCK["$XDG_RUNTIME_DIR/kaiki.sock"]
    LIVE -->|fallback| DOM["theme / calendar / menu"]
```

- **Strict isolation (`depguard`):** `github.com/charmbracelet/{bubbletea,bubbles,lipgloss}` are allowed only inside `internal/tui`. Domain modules, `internal/app`, and `kaikid` do not know about them.
- **`Backend` seam:** the `tea.Model` logic is separated from transport and system calls by the narrow `Backend` interface. Production uses `LiveBackend` (RPC + live subscription to `kaiki.sock`, with an automatic local fallback when the daemon is not running); tests use a deterministic in-memory fake with no TTY and no `time.Sleep`.
- **Shared palette:** `lipgloss` styles are built from the active `theme.ResolvedTheme` and redrawn on the fly on a `TopicTheme` event from `kaikid`.

## Modes and navigation

`kaiki tui [keybinds|wifi|power|clip|theme|calendar|pomodoro]` opens in a floating `kitty` window (memory is used only while it is open) with native `fcitx5-mozc` input (RU/EN/JP):

- **Tabs:** `Tab` / `Shift+Tab` or `1`–`7` switch modes without restarting the process.
- **Search without clashing with `j`/`k`:** in normal mode `j`/`k` and the arrows move; `/` (or `Ctrl+F`) starts a live UTF-8 filter (`bubbles/textinput`), during which the arrows and `Ctrl+J`/`Ctrl+K` still move the cursor; `Esc` clears the filter.
- **Dangerous actions are guarded:** `power` (`logout`, `reboot`, `poweroff`) and clearing the `clip` history (`W`) open a confirmation dialog where **only an explicit `y`** confirms (an accidental double `Enter` does nothing).
- **Wi-Fi:** saved profiles connect directly through `ConnectSavedWiFi`; new secured networks ask for a password via a masked `textinput.EchoPassword` (plain text never reaches the terminal's output buffer).
- **Calendar and Pomodoro:** `h`/`l`/`t` move between days, `a` adds a task or a time block such as `09:30-10:30 Title`, `Space`/`Enter` toggles completion, `d` deletes; in Pomodoro `Space` starts/pauses, `r` resets, `s` skips a phase, `p` cycles presets (`25/5 → 50/10 → 15/3`).

## Live subscription and testability

`LiveBackend.Subscribe` opens a separate Unix connection to `kaiki.sock` (so it does not compete with one-off RPC calls), subscribes to `TopicTheme`, `TopicCalendar`, and `TopicPomodoro`, and delivers events to the `Model` through an idiomatic `tea.Cmd` (`waitDaemonEventCmd`). If the socket is unavailable, the subscription quietly degrades to local mode without errors.
