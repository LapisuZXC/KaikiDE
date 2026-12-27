# The `kaikid` daemon and the streaming `kaiki waybar` adapter

`kaikid` (CGO-free, original RSS target ~8–14 MB; budgets per [ADR-0004](adr/0004-rice-first-priorities.md)) is KaikiDE's resident background daemon serving `$XDG_RUNTIME_DIR/kaiki.sock` (NDJSON JSON-RPC 2.0 + pub-sub, see [`protocol.md`](protocol.md)).

## `kaikid` lifecycle

1. Starts `platform/ipc.Server` on `$XDG_RUNTIME_DIR/kaiki.sock` (or `--socket=<path>`) with mode `0600` and protection against a second instance (`ErrAlreadyRunning`).
2. Registers all `v1/*` methods: `ping`, `theme.{list,current,switch}`, `anim.{status,apply}`, `calendar.{vaults,set_vault,day,month,add,toggle,delete}`, `pomodoro.{status,toggle,reset,skip,preset}`, `packs.changed`, `lang.{list,set}`, `sound.{status,set,play}` (the `sound` topic pushes `updated` with the status when it changes), `notify.{state,bar,dismiss,clear,release,invoke,reply,dnd,hub,rule,sound,system,terminal}` (the `notify` topic pushes `state` after every change, with a growing `seq`, and `popup` for each notification that should pop up; a change answers `{"ok": true}`, `rule` answers the new state; see [`notifications.md`](notifications.md)).
3. Connects to the session D-Bus (`platform/dbus`) on a best-effort basis for its own calls (the language menu, calendar reminders); keeps working without D-Bus. It restores the notification history from `$XDG_STATE_HOME/kaiki/notifications.json` and reads the per-app rules.
4. Starts its background loops:
   - **Adaptive scheduler:** the Pomodoro ticker switches between `1s` (timer `running`) and `15s` (`idle`/`paused`), waking immediately on a `v1/pomodoro.*` RPC; a separate ticker calls `calendar.CheckReminders` every `20s`.
   - **Notification server:** takes `org.freedesktop.Notifications` on its own connection and is the desktop's notification daemon (ADR-0010). While another daemon holds the name it retries every 5 s; if the bus connection goes, it takes the name again.
   - **History writer:** writes the notification history a second after a change.
   - **Parts:** runs the loops of the built-in parts that are on (for `calendar`: the adaptive scheduler above and the vault watcher below) and stops them when `features.json` or `v1/features.set` switches a part off. A running Pomodoro timer is paused then.
   - **Settings watcher:** follows `~/.config/kaiki/notifications.json`, so a rule or `"history": false` applies at once, and `sounds.json` and `local.json` for the sound settings ([`sound.md`](sound.md)), and `plugins.json`, after which it rewrites the bar file of the plugin buttons ([`plugins.md`](plugins.md)). kaikid also writes that file once when it starts.
   - **System watch:** asks systemd for failed units every minute and walks `/etc` for `.pacnew` files once `/var/log/pacman.log` has changed, dropping listed files that are gone (`internal/syshealth`); a unit is announced at most once an hour, more than three at once as one notification; publishes `system` on the `notify` topic.
   - **Device watch (`platform/uevent`):** reads the kernel's uevent netlink socket and sounds USB devices plugged in and pulled ([`sound.md`](sound.md#devices-and-power)).
   - **Power watch (`platform/dbus`, system bus):** follows UPower for the charger and battery sounds and logind's `PrepareForSleep` for the quiet period around a sleep. Both watches are best-effort: without the socket, the system bus or UPower, kaikid logs one line and goes on.
   - **Vault watcher (`platform/watch`):** watches the active vault's Daily Notes directory with a `250ms` debounce and publishes `TopicCalendar` (`file_changed`) on external saves from Obsidian; `v1/calendar.set_vault` restarts the watch on the new directory. When the directory it follows, or `~/.config/kaiki` for the settings watcher, is deleted or replaced, kaikid looks for it again every few seconds without making a new one, and then reads the settings again or publishes `file_changed` with the directory as its `path`.
   - **Wine DPI:** once per start, matches the DPI of a `~/.wine` that KaikiDE created to the focused monitor ([`wine.md`](wine.md)). It ends at once when there is no such prefix.
5. On `SIGINT`/`SIGTERM`, cancels background loops (the bus name released, the uevent socket and the system bus connection closed), waits for handlers via `srv.Shutdown(ctx)` (5s timeout), and removes `kaiki.sock`. Only then, when nothing can change it any more, it writes the notification history one last time. It then waits for the sounds it started to end (each is stopped after 15 s at the latest, [`sound.md`](sound.md)), so no player outlives kaikid.

## CLI and the zero-fork Waybar stream

- `kaiki calendar` and `kaiki pomodoro` route calls to a live `kaiki.sock` and transparently fall back to a local `calendar.Service` when `kaikid` is not running.
- `kaiki theme switch` and `kaiki anim apply` also go through `kaiki.sock` when the daemon is alive, so Waybar subscribers update instantly.
- `kaiki waybar battery` is the exception: it prints one line and exits, and Waybar runs it on an interval and after each click (see [`power.md`](power.md)).
- `kaiki waybar lang` streams without `kaikid`: it listens to Hyprland and fcitx5 itself (see [`lang.md`](lang.md)).
- `kaiki waybar <pomodoro|theme>` keeps one persistent connection to `kaiki.sock` (**no fork/exec per tick**): it subscribes to the topic, requests a fresh state snapshot, and prints `WaybarPayload` frames line by line to `stdout`. When `kaikid` restarts, it reconnects with exponential backoff (`500ms` → `5s`).
