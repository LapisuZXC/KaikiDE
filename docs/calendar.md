# Calendar (`internal/calendar`), D-Bus (`platform/dbus`), and watcher (`platform/watch`)

The module provides non-destructive work with daily notes (plain Markdown files, its own or an Obsidian vault's Daily Notes), a Pomodoro state machine, and deduplicated reminders for the day's events.

## Architecture and dependency isolation

```mermaid
flowchart LR
  OBS["Local notes or an\nObsidian vault (.md)"] <--> CAL["internal/calendar\nMarkdown · Pomodoro · Reminders"]
  CAL --> REN["renameio/v2"]
  CAL -. "Notifier port" .-> DBUS["platform/dbus\n(godbus/dbus/v5, CGO-free)"]
  WATCH["platform/watch\n(fsnotify, CGO-free)"] -->|"debounced dir events"| OBS
```

- `github.com/godbus/dbus/v5` is allowed only inside `internal/platform/dbus` (`depguard`): notifications go directly through `org.freedesktop.Notifications.Notify` without fork/exec of `notify-send`, and do-not-disturb is controlled through SwayNC's D-Bus API (`GetDnd`/`SetDnd`).
- `github.com/fsnotify/fsnotify` is allowed only inside `internal/platform/watch` (`depguard`): it watches **directories** rather than single files, to survive atomic renames on save by Obsidian and `renameio/v2`, with a trailing-edge debounce.

## `internal/calendar` invariants

- **Non-destructive Markdown:** `AddItem`, `ToggleItem`, and `DeleteItem` change only checkbox lines outside fenced code blocks (` ``` ` / `~~~`), leaving YAML frontmatter, wikilinks `[[...]]`, RU/EN/JP UTF-8 text, and other sections byte-for-byte intact.
- **Private notes protection:** any path with a `_private` segment and any path traversal outside the vault root is rejected (`ErrUnsafePath`).
- **Obsidian is opt-in.** Notes live in the `Local` vault (`~/.local/share/kaiki/calendar/daily_notes`) until the user picks an Obsidian vault; see [Where the notes live](#where-the-notes-live).
- **Pomodoro and reminders:** the timer runs on an injected clock `Now()`, resets `sessions_today` automatically when the day changes, and is stored atomically in `~/.local/state/kaiki/pomodoro.json` (`$XDG_STATE_HOME`), next to `calendar.json` with the active vault. Reminders fire 8–10 minutes before an event (`normal`) and at its start (`-1..0` minutes, `critical`), with deduplication and retry when D-Bus is temporarily unavailable.

## Where the notes live

Having Obsidian installed is not a request to have notes written into a vault, so the calendar asks. `~/.config/kaiki/calendar.json` holds the answer:

```json
{ "source": "local" }
```

- **`local` (the default, also without the file):** notes go to the `Local` vault. Obsidian's vault list (`~/.config/obsidian/obsidian.json`) is read only to offer the vaults as choices; no vault is watched, read or written.
- **`obsidian`:** notes go to the Obsidian vault picked last (its name is state: `~/.local/state/kaiki/calendar.json`), into the folder its Daily Notes plugin uses. A vault that is no longer there falls back to `Local`, never to another vault. Written by hand with no vault picked yet, it means the vault open in Obsidian.

The panel's "Vault:" row lists `Local` and one "Obsidian: <name>" entry per vault. Picking an entry there, or with `kaiki calendar set-vault <name>`, is the consent: it writes `source` and remembers the name. `Local` always names the built-in vault, so an Obsidian vault of that name cannot be picked. `kaikid` rereads both files on every call; its file watcher follows a hand edit after the next pick or restart.

**Upgrading from 0.4 or earlier.** There the vault open in Obsidian was used without asking. A vault picked by name back then (the state file names a vault Obsidian still lists) stays selected, and `"source": "obsidian"` is written on first use. Everyone else starts on `Local`; notes already written into a vault stay there and show again once that vault is picked.

## Opening a day's note

`kaiki calendar open [--dry-run] [YYYY-MM-DD]` (the Waybar clock's right click) shows the note outside the panel, and never creates one:

| Active vault | Note exists | What opens |
|---|---|---|
| Obsidian | either | `xdg-open obsidian://open?vault=…&file=…`; Obsidian creates a missing note itself |
| `Local` | yes | `xdg-open <note.md>`: the default Markdown app |
| `Local` | no | the calendar panel, where the first entry creates the note |

`--dry-run` prints the URI or the file path and starts nothing. `SUPER + SHIFT + C` opens the panel (`kaiki ui calendar`).
