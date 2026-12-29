# ADR-0010: kaikid Is the Notification Daemon

- **Status:** Accepted; all three steps landed
- **Date:** 2026-12-22
- **Amends:** [ADR-0008](0008-de-inspired-by-hyde.md), which ruled out a first-party notification daemon
- **Related:** [ADR-0002](0002-ipc-ndjson-jsonrpc.md), [ADR-0006](0006-quickshell-pretty-ui-and-templates.md), [ADR-0009](0009-xdg-config-state-cache.md)

## Context

In 0.3 KaikiDE replaced SwayNC with its own notification hub. The first version put the whole notification server in the Quickshell shell: `NotificationCenter.qml` owned `org.freedesktop.Notifications` through Quickshell's `NotificationServer` and kept the history, Do Not Disturb, the unread count and the Waybar bell status in QML.

That breaks ADR-0006, which keeps QML a thin view and all domain logic and state in Go. The review of the hub found the cost in practice:

- The logic had no tests: `qmltestrunner` does not run on the development machine, and the bugs the review found (a Clear all that looked disabled, a pile that left an invisible card, blank popups, a stale bell) all lived in untested QML state.
- When the shell is down or restarting, nobody owns the bus name: notifications are lost and the history goes with the process.
- The roadmap adds history on disk, per-app rules and sounds, and a System tab. In the shell they would all grow QML further.

Four ways were weighed:

1. **Record an exception and keep the server in the shell.** No rewrite, and Quickshell parses the specification (images, markup, actions, inline reply). But the logic stays untested, the shell's lifetime limits the daemon's, and every roadmap item lands in QML.
2. **Keep the D-Bus server in the shell and move the state to kaikid.** The state becomes testable, but the live notification object that actions and replies need stays in QML, so there are two sources of truth to keep in step in both directions, and the shell is still the daemon.
3. **Make kaikid the daemon.** kaikid owns the bus name with godbus (pure Go, already a dependency), keeps the state and pushes events to the shell. The specification has to be implemented here (image data, markup, replacement, timeouts, the inline-reply extension), in return for full tests and a daemon that outlives the shell.
4. **Use an external daemon (mako, dunst, SwayNC) behind our own UI.** None offers a history API worth building a hub on, and KaikiDE had just left SwayNC.

## Decision

kaikid is the notification daemon (option 3).

1. **`internal/notify`** holds the domain state as a leaf package: the history (newest first, capped), transient notifications, replacement by id, close reasons, Do Not Disturb, the hub's open state, read and unread, and the Waybar bell status. It knows nothing of D-Bus or the socket and is tested through its external test package.
2. **`internal/platform/dbus`** gains the server side of the freedesktop specification: `Notify`, `CloseNotification`, `GetCapabilities`, `GetServerInformation`, and the `NotificationClosed`, `ActionInvoked` and `NotificationReplied` signals. Image data from a sender is written as a PNG under `$XDG_RUNTIME_DIR/kaiki/notify/`, so the shell shows a file and the bus carries no pixels.
3. **kaiki.sock** gains the `notify` topic and `v1/notify.*` methods. The shell subscribes and draws; it sends user actions (dismiss, invoke, reply, open and close the hub, Do Not Disturb) back as calls.
4. **The shell is a view.** `NotificationCenter.qml` becomes a client of kaikid. Presentation stays in QML: the talisman's kanji, the layouts, motion and popup timing.
5. **`kaiki notify` and `kaiki waybar notify`** talk to kaikid, so the bell works whether or not the shell runs.
6. **Delivery in three steps:** the domain package; the D-Bus server and the socket API; then the switch, where kaikid takes the bus name and the shell stops owning it. Until the switch the shell keeps its own server, so there is never a release with two owners or none.

## Consequences

- The notification logic is covered by Go tests, and ADR-0006 holds again.
- A shell restart no longer drops notifications or the history; a kaikid restart does, and systemd brings kaikid back.
- KaikiDE implements the parts of the specification Quickshell used to cover, and has to keep up with the inline-reply extension that KDE defined.
- History on disk, per-app rules and sounds build on `internal/notify` in Go.
