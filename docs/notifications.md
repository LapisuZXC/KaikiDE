# Notifications (`shell/Notification*.qml`, `kaiki notify`)

Since 0.3 the KaikiDE shell is the notification daemon: Quickshell owns `org.freedesktop.Notifications` on the session bus, and SwayNC is no longer part of the desktop. Popups, the history, Do Not Disturb and the unread count are one state in one process, so the hub, the popups, `SUPER + N` and the Waybar bell can never disagree.

## Pieces

- **`NotificationCenter.qml`:** the `NotificationServer` and its state: the history (newest first, in memory for now), Do Not Disturb, the unread count. It answers the `notify` IPC target and sends Waybar signal 11 after every change. A notification the sender withdraws (`CloseRequested`) leaves the history too; one with the `transient` hint pops up but is never kept.
- **`Talisman.qml`:** one notification drawn as an ofuda talisman: the app's kanji down a side strip, an urgency seal (`微` low, `常` normal, `急` critical, with `祟` added to a critical one's strip), summary, body, image and the sender's actions. Long text shows three lines until **more** expands it, is selectable, and opens links and absolute paths on click; **copy** puts summary and body on the clipboard. A talisman glitches in and burns away (right click or `✕`). In a light theme, or with the animation intensity `reduced`, it bleeds in and out like ink instead.
- **`NotificationPopups.qml`:** the popups in the top-right corner (layer namespace `kaiki-notifications`), at most four. Low stays 4 s, normal 7 s, critical until dismissed; a sender's own timeout wins. The pointer over a popup pauses it. A popup that times out leaves the screen, not the history. A click runs the sender's default action, or opens the hub when there is none.
- **`NotificationHub.qml`:** the hub (`怪奇 · 御札`, layer namespace `kaiki-notification-hub`), a drawer on the right. Each app's notifications hang as talismans on their own rope with shide streamers; **burn all** clears a rope, **Clear all** the whole board. The side column holds the tabs as ema plaques and the nook reserved for the future mascot, where a placeholder ghost already comments on the board. Inline replies are typed here. Closing the hub marks everything read. `Esc` closes it.

## Do Not Disturb

While it is on, popups stay hidden but the history still fills; critical notifications break through. It lives in memory and starts off with each shell start.

## Commands

```bash
kaiki notify [--dry-run] toggle|open|close   # the hub; SUPER + N runs toggle
kaiki notify [--dry-run] clear               # dismiss everything
kaiki notify [--dry-run] dnd [on|off|toggle] # Do Not Disturb; the bell's right click runs toggle
kaiki waybar notify                          # one JSON line for the Waybar bell
```

Each `kaiki notify` command is one `qs ipc -c kaiki call notify <function>`. `kaiki waybar notify` prints what `notify bar` returns: the bell glyph with the unread count, `alt` (`none`, `unread`, `dnd`) and the classes `unread`, `critical` and `dnd` for `style.css`. With the shell down it prints the bell with `alt` `off`, never a stale count. Waybar runs it once and again on signal 11 (`SIGRTMIN+11`), so nothing polls.

## Upgrading from SwayNC

Only one program can own `org.freedesktop.Notifications`. A fresh install starts no SwayNC, but a config written before 0.3 still does, and then the shell cannot take the name. Remove `hl.exec_cmd("swaync")` from `~/.config/hypr/hyprland.lua`, point `SUPER + N` at `kaiki notify toggle` in `keybinds/system.lua`, and use the `custom/notification` module of the default `waybar/config.jsonc`; then `sudo pacman -Rns swaync`. The SwayNC theme target still themes SwayNC while it is installed. `kaiki diag health` lists the shell (`qs -c kaiki`) among the daemons.

## What comes next

The history on disk with bounds, per-app rules and sounds in `~/.config/kaiki/notifications.json`, the System tab (failed units, `.pacnew` files), and shader versions of the glitch and the burn: see the [roadmap](roadmap.md).
