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

- `github.com/godbus/dbus/v5` is allowed only inside `internal/platform/dbus` (`depguard`): notifications go directly through `org.freedesktop.Notifications.Notify` without fork/exec of `notify-send`.
- `github.com/fsnotify/fsnotify` is allowed only inside `internal/platform/watch` (`depguard`): it watches **directories** rather than single files, to survive atomic renames on save by Obsidian and `renameio/v2`, with a trailing-edge debounce.

## `internal/calendar` invariants

- **Non-destructive Markdown:** `AddItem`, `ToggleItem`, and `DeleteItem` change only checkbox lines outside fenced code blocks (` ``` ` / `~~~`), leaving YAML frontmatter, wikilinks `[[...]]`, RU/EN/JP UTF-8 text, and other sections byte-for-byte intact. Every line keeps its own ending (LF or CRLF) and a note without a final newline does not get one; an added line takes the ending most lines have.
- **A task is changed only as it was shown.** Every listed item carries its whole line (`line`). A toggle or delete sends that back beside `line_idx`, and is refused with `ErrNoteChanged`, before anything is written, when the note holds something else on that line by now (an edit in Obsidian, a sync, a second client). The panel and the TUI then read the day again. `kaiki calendar toggle` and `delete` take it as `--line=<text>` (the `line` of `kaiki calendar --json day`); without it only the line number is checked, so scripts should pass it. `add`, `toggle`, `delete` and `set-vault` take `--dry-run`: the change is checked as usual, printed with the note it would go to, and not made.
- **Private notes protection:** any path with a `_private` segment and any path traversal outside the vault root is rejected (`ErrUnsafePath`), also when a symlink leads there. A month (`v1/calendar.month`) looks up each folder once for all its notes and forgets it with the request; every note itself is checked.
- **Obsidian is opt-in.** Notes live in the `Local` vault (`~/.local/share/kaiki/calendar/daily_notes`) until the user picks an Obsidian vault; see [Where the notes live](#where-the-notes-live).
- **Pomodoro and reminders:** the timer runs on an injected clock `Now()`, resets `sessions_today` automatically when the day changes, and is stored atomically in `~/.local/state/kaiki/pomodoro.json` (`$XDG_STATE_HOME`), next to `calendar.json` with the active vault. Reminders fire ahead of an event (`normal`; 10 minutes by default, see [Settings](#settings)) and at its start (`-1..0` minutes, `critical`), with deduplication and retry when D-Bus is temporarily unavailable: `kaikid` connects to the session bus when it has something to show (`dbus.SessionClient`), again after the bus was away, and logs each outage once.

## Where the notes live

Having Obsidian installed is not a request to have notes written into a vault, so the calendar asks. `~/.config/kaiki/calendar.json` holds the answer:

```json
{ "source": "local" }
```

- **`local` (the default, also without the file):** notes go to the `Local` vault. Obsidian's vault list (`~/.config/obsidian/obsidian.json`) is read only to offer the vaults as choices; no vault is watched, read or written.
- **`obsidian`:** notes go to the Obsidian vault picked last (its name is state: `~/.local/state/kaiki/calendar.json`), into the folder its Daily Notes plugin uses and under the names it gives them ([below](#names-of-an-obsidian-vaults-notes)). A vault that is no longer there falls back to `Local`, never to another vault. Written by hand with no vault picked yet, it means the vault open in Obsidian.

The panel's "Vault:" row lists `Local` and one "Obsidian: <name>" entry per vault. Picking an entry there, or with `kaiki calendar set-vault <name>`, is the consent: it writes `source` and remembers the name. `Local` always names the built-in vault, so an Obsidian vault of that name cannot be picked. `kaikid` rereads both files on every call; its file watcher follows a hand edit after the next pick or restart.

### Names of an Obsidian vault's notes

The folder and the date format come from the vault's `.obsidian/daily-notes.json`, which kaiki only reads. The format is Obsidian's (Moment.js); a `/` in it makes subfolders, and `[text]` in brackets stays as it is written: `YYYY/MM/YYYY-MM-DD`, `DD.MM.YYYY`, `[Daily] YYYY-MM-DD dddd`.

| | Tokens kaiki follows |
|---|---|
| Year | `YYYY`, `YY`, `Y`; `GGGG` (of the ISO week) |
| Quarter, month | `Q`; `M`, `MM`, `MMM`, `MMMM` |
| ISO week | `W`, `WW` |
| Day | `D`, `DD`, `Do`; `DDD`, `DDDD` (of the year); `d`, `E`, `dd`, `ddd`, `dddd` (of the week) |

- **Names of months and days are the English ones.** The vault does not say which language Obsidian runs in, so with another language a format that has `MMM`, `MMMM`, `dd`, `ddd`, `dddd` or `Do` gives other names than Obsidian's: kaiki does not find those notes and starts its own.
- **A format kaiki cannot follow is not guessed at:** the notes are then named `YYYY-MM-DD.md` in the daily folder, as without a format. That is a format with any other token (a time of day, the weeks `w`, `gggg` and `e`, whose start depends on the language) or a backslash, one that gives several days the same note (`YYYY-MM`), and one that leads out of the folder.
- **A `YYYY-MM-DD.md` note that is already in the daily folder keeps its day,** whatever the format. Earlier versions of kaiki named every note so, and those stay in use. When Obsidian has a note of its own for that day, move the tasks over and delete the `YYYY-MM-DD.md` one to switch the day to it.
- **The file watcher looks at the daily folder itself.** With a format that makes subfolders, an edit made in Obsidian shows the next time the day is read, for example when the panel opens.
- The daily note template is not applied to a note kaiki creates.

**Upgrading from 0.4 or earlier.** There the vault open in Obsidian was used without asking. A vault picked by name back then (the state file names a vault Obsidian still lists) stays selected, and `"source": "obsidian"` is written on first use. Everyone else starts on `Local`; notes already written into a vault stay there and show again once that vault is picked.

## Settings

`~/.config/kaiki/calendar.json` holds the calendar's settings; the settings hub's Calendar section (`kaiki ui settings calendar`, or `S` in the calendar panel) and the commands below write the same file.

```json
{ "source": "obsidian", "reminder_lead_min": 15 }
```

- **`reminder_lead_min`** (0–120, default 10) is how long before an event its early reminder comes. The reminder stays due for three minutes, so a late check does not lose it. `0` switches it off; the reminder at the start stays.
- **The pomodoro lengths** (1–180 minutes each, 25 and 5 by default) are part of the timer's state, `~/.local/state/kaiki/pomodoro.json`, not of this file.

```sh
kaiki calendar [--json] settings                               # the source and the reminder lead
kaiki calendar settings [--dry-run] --reminder-lead=<0-120>    # "default" takes the key out of the file
kaiki calendar [--json] vaults                                 # the vaults to choose from
kaiki calendar add [--dry-run] [--day=YYYY-MM-DD] [--time=HH:MM[-HH:MM]] <title>
kaiki pomodoro preset [--keep-timer] <focus-min> <break-min>
kaiki pomodoro skip                                            # on to the next interval
```

`kaiki pomodoro preset` starts the timer over at the new focus length, as the panel's `25/5` and `50/10` buttons do. With `--keep-timer` an interval that is running or paused goes on, and the new lengths start with the next one; this is what the settings hub sends.

Only the key that changes is written: the other keys of the file, also ones this version does not know, stay as they are, and a value that is already in effect writes nothing. What a wrong file does depends on what is wrong, and no case writes over it:

- **A `reminder_lead_min` that is not a whole number from 0 to 120** is a typo in one setting, treated as a bad value in `sounds.json` is: the 10-minute default applies, notes and reminders go on, and the problem is said in kaikid's log, by `kaiki calendar settings` and above the hub's rows. A write to the lead (`--reminder-lead`, the hub) is refused until the value is repaired by hand; picking a vault still works and leaves the value alone.
- **A file that does not parse, or a `source` other than `local` or `obsidian`,** says nothing about where the notes live, and guessing could mean a vault nobody chose. It is an error that names the file: until it is repaired the calendar reads no notes and sends no reminders, and kaikid's log says so once.

`calendar.json` has two writers, the pick of a vault and the reminder lead, and both go through kaikid when it runs, so one lock inside kaikid keeps them from losing each other's key; `kaiki calendar` writes the file itself only when no kaikid answers.

**RPC.** `v1/calendar.settings` without parameters returns `{source, reminder_lead_min, ranges, problem?}`, where `ranges` gives `{min, max, default}` for `reminder_lead_min`, `focus_min` and `break_min`, and `problem` is set while the default stands in for a bad `reminder_lead_min`. With `{"reminder_lead_min": n}` or `{"reset": ["reminder_lead_min"]}` it writes that and returns the same object; kaikid then publishes `calendar` / `settings_changed` with it. `v1/pomodoro.preset` takes `{focus_min?, break_min?, keep_timer?}`: a length that is not named stays. The `reminder` event's `stage` is `pre` for the early reminder (it was `pre10`) and `now` for the one at the start.

## Switching it off

`kaiki feature off calendar` stops reminders, the Pomodoro timer and the watch on the notes folder, and no folder is made. `kaiki calendar` and `kaiki pomodoro` then exit with 3 and name the way back; `kaiki ui calendar` does nothing and exits with 0. Its section leaves the settings hub, whose Parts section has the same switch. Notes and `calendar.json` are not touched. The keybinds go too: see [`desktop.md`](desktop.md#keybinds-of-a-part-that-is-off). The clock on the bar still calls the panel, and nothing opens; `kaiki feature off --dry-run calendar` names such lines of your bar config.

## Opening a day's note

`kaiki calendar open [--dry-run] [YYYY-MM-DD]` (the Waybar clock's right click) shows the note outside the panel, and never creates one:

| Active vault | Note exists | What opens |
|---|---|---|
| Obsidian | either | `xdg-open obsidian://open?vault=…&file=…`; Obsidian creates a missing note itself |
| `Local` | yes | `xdg-open <note.md>`: the default Markdown app |
| `Local` | no | the calendar panel, where the first entry creates the note |

`--dry-run` prints the URI or the file path and starts nothing. `SUPER + SHIFT + C` opens the panel (`kaiki ui calendar`).
