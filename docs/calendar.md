# Calendar (`internal/calendar`), D-Bus (`platform/dbus`), and watcher (`platform/watch`)

The module provides non-destructive work with Obsidian Daily Notes, a Pomodoro state machine, and deduplicated reminders for the day's events.

## Architecture and dependency isolation

```mermaid
flowchart LR
  OBS["Obsidian vaults\n(Daily Notes .md)"] <--> CAL["internal/calendar\nMarkdown · Pomodoro · Reminders"]
  CAL --> REN["renameio/v2"]
  CAL -. "Notifier port" .-> DBUS["platform/dbus\n(godbus/dbus/v5, CGO-free)"]
  WATCH["platform/watch\n(fsnotify, CGO-free)"] -->|"debounced dir events"| OBS
```

- `github.com/godbus/dbus/v5` is allowed only inside `internal/platform/dbus` (`depguard`): notifications go directly through `org.freedesktop.Notifications.Notify` without fork/exec of `notify-send`, and do-not-disturb is controlled through SwayNC's D-Bus API (`GetDnd`/`SetDnd`).
- `github.com/fsnotify/fsnotify` is allowed only inside `internal/platform/watch` (`depguard`): it watches **directories** rather than single files, to survive atomic renames on save by Obsidian and `renameio/v2`, with a trailing-edge debounce.

## `internal/calendar` invariants

- **Non-destructive Markdown:** `AddItem`, `ToggleItem`, and `DeleteItem` change only checkbox lines outside fenced code blocks (` ``` ` / `~~~`), leaving YAML frontmatter, wikilinks `[[...]]`, RU/EN/JP UTF-8 text, and other sections byte-for-byte intact.
- **Private notes protection:** any path with a `_private` segment and any path traversal outside the vault root is rejected (`ErrUnsafePath`).
- **Clean-Arch fallback:** without `~/.config/obsidian/obsidian.json`, the local directory `~/.local/share/kaiki/calendar/daily_notes` is used (vault `"Local"`).
- **Pomodoro and reminders:** the timer runs on an injected clock `Now()`, resets `sessions_today` automatically when the day changes, and is stored atomically in `~/.local/state/kaiki/pomodoro.json` (`$XDG_STATE_HOME`), next to `calendar.json` with the active vault. Reminders fire 8–10 minutes before an event (`normal`) and at its start (`-1..0` minutes, `critical`), with deduplication and retry when D-Bus is temporarily unavailable.
