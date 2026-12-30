# Notifications (`internal/notify`, `shell/Notification*.qml`, `kaiki notify`)

Since 0.3 KaikiDE has its own notifications and SwayNC is no longer part of the desktop. **kaikid is the notification daemon** ([ADR-0010](adr/0010-kaikid-notification-daemon.md)): it owns `org.freedesktop.Notifications` on the session bus and keeps the history, Do Not Disturb, the hub's open state and the unread count in one place. The shell draws that state and sends back what the user does, so the hub, the popups, `SUPER + N` and the Waybar bell can never disagree, and a shell restart loses nothing.

## The daemon

- **`internal/notify`:** the state, tested in Go. The history is newest first, capped at 200 and kept on disk (see below). A sender replacing its notification (same id) updates it in place and pops it up again (a popup still on screen stays, moves to the top and gets its whole time anew); one with the `transient` hint pops up but is never kept (and when it would not pop up, under Do Not Disturb, with the hub open or by a rule, it expires at once; at most 32 wait for their popup); the replacement follows its own `transient` hint; one the sender withdraws (`CloseNotification`) leaves the history. `Service` tells senders why a notification closed (`Dismissed` by the user, `Closed` by the sender, `Expired` for a transient popup that went or one that fell off the full history), forwards actions (`ActionInvoked`) and inline replies (`NotificationReplied`), and computes the Waybar bell. One change runs at a time, so states reach the shell in order. Every change sends the whole state, so a notification's size on the wire and its cut form are worked out once, on arrival. A sender's fields are cut on arrival: 256 bytes for the app name, 1 KB for the summary, 16 KB for the body.
- **`internal/platform/dbus`:** the specification's server side on its own session connection: `Notify`, `CloseNotification`, `GetCapabilities` (`body`, `body-markup`, `body-hyperlinks`, `actions`, `icon-static`, `persistence`, `inline-reply`, `sound`), `GetServerInformation` (`KaikiDE`, spec 1.2) and the three signals. An image is taken in the specification's order: `image-data`, then `image-path` (a file path, a `file://` URI or an icon name; other URLs are dropped, so the shell never fetches what a sender points at), then the app icon, and `icon_data` only without one. Image data is written as a PNG under `$XDG_RUNTIME_DIR/kaiki/notify/`, named by its content and removed once nothing shows it. Tested on a private `dbus-daemon` by `make test-integration`.
- **kaikid:** takes the name at start. While another daemon holds it (an older shell, SwayNC), it says so once in its log and tries again every 5 s. It answers `v1/notify.{state,bar,dismiss,clear,release,invoke,reply,open,dnd,hub,rule,sound,system,terminal,repair,settings}`, pushes `state`, `popup` and `settings` on the `notify` topic, and sends Waybar signal 11 when the bell changes.

## What a body may hold

The summary, the app name, the action labels and the reply placeholder are plain text, as the specification says, and the shell draws them as such. The body may carry markup, so kaikid (`internal/notify/markup.go`) turns it into `body_html`, rich text the shell shows as it is:

- **Kept:** `<b>`, `<i>`, `<u>` and `<a href>` to `http`, `https`, `mailto` or a local `file`, without any other attribute. A line break and `<br>` start a new line.
- **Dropped:** images, which are not in `GetCapabilities` and would tell the sender when a notification was seen, every other HTML tag (its text stays) and links with any other scheme.
- **Both kinds of sender read right.** An entity (`&amp;`, `&lt;`) is the character it stands for, so a sender that escapes its text is not escaped twice. A `&` or `<` that begins neither an entity nor an HTML tag is text, so `1 < 2 & 3` and `List<String>` from a sender that does not escape are shown whole.
- **Bare URLs and absolute paths** become links, the first 100 of a body.
- **A file link never starts a program.** The shell opens web and mail links itself and sends a `file://` link to kaikid (`v1/notify.open`), which looks at the file at that moment, through its symlinks: an executable, a `.desktop` file, a script or another launcher (`.exe`, `.jar`, `.AppImage`) opens the folder it is in instead. On a file system without permissions (a FAT or NTFS mount) every file counts as executable.

`body` is still the text as the sender wrote it: it is what the history file and `kaiki notify show` keep. `body_html` is made anew when the history is read, and is absent when the body is plain text. A body is kept up to 16 KiB; with a history of many long ones the hub and `kaiki notify show` get the oldest cut to about 4 KB, marked with `…` (see [`protocol.md`](protocol.md#notification-bodies)). At most 16 buttons are kept per notification.

## Pieces

- **`NotificationCenter.qml`:** the shell's mirror of kaikid's state, fed by `KaikiClient.qml` from the `notify` topic. User actions (dismiss, clear, invoke, reply, Do Not Disturb, opening and closing the hub) go back as `v1/notify.*` calls. It also holds the helpers both hubs use and the layout setting.
- **`NotificationBody.qml`:** the content both looks share: app and time, summary, body, image, the sender's actions and the inline reply. Long text shows three lines until **more** expands it, is selectable, and opens links and absolute paths on click ([what a body may hold](#what-a-body-may-hold)); the pointer over a link shows its real target; **copy** puts summary and body on the clipboard.
- **`Talisman.qml`:** one notification drawn as an ofuda talisman: the app's kanji down a side strip and an urgency seal (`微` low, `常` normal, `急` critical, with `祟` added to a critical one's strip) around the shared content. A talisman glitches in and burns away (right click, `✕`, its timeout); a swipe left flicks it off: it flies away and fades in a fraction of a second, and the slips below close up at once. Both are fragment shaders over the slip (`shell/shaders/glitch.frag`, `burn.frag`): the glitch tears the slip into bands that jolt sideways, its colours split and red and accent ghosts trail outside it; the burn sends a ragged ember front up the paper. They draw into a layer with a transparent margin, so a band or the pin is not cut at the slip's edge. The compiled `.qsb` files ship beside the QML, so qt6-shadertools is needed only to change them: `make shaders` rebuilds them and records the sources' hashes in `sources.sha256`, which `make script-test` (and CI) checks. In a light theme, or with the animation intensity `reduced`, it bleeds in and out like ink instead.
- **`NotificationCard.qml`:** the same content as a plain card, for the stacks layout. The theme's `ui.layout` sets its shape: rounded and slightly translucent for `glass` (Kage), chamfered corners for `shrine` (Yomi), an accent strip and a flat offset shadow for `ledger` (Shiro); any other layout gets the rounded card. A critical card has a red strip. It slides in and fades out; a swipe left dismisses it too.
- **`NotificationPopups.qml`:** the popups, talismans or plain cards to match the layout, in the top-right corner (layer namespace `kaiki-notifications`), at most four. Low stays 4 s, normal 7 s (both numbers and the limit are [settings](#settings)), critical until dismissed; a sender's own timeout wins, critical included, and a sender's `0` means it stays. The pointer over a popup holds it; its time goes on from there when the pointer leaves. A popup that times out or is dismissed (`✕`, right click, a swipe) leaves the screen, not the history: burn it in the hub to forget it. A transient notification is forgotten with its popup. Nothing pops up while the hub is open. A click runs the sender's default action, or opens the hub when there is none.
- **`NotificationHub.qml`:** the hub (`怪奇 · 御札`, layer namespace `kaiki-notification-hub`), a drawer on the right. Each app's notifications hang as talismans on their own rope with shide streamers; **burn all** clears a rope, **Clear all** the whole board. The side column holds the tabs as ema plaques and the nook reserved for the future mascot, where a placeholder ghost already comments on the board. Inline replies are typed here. Closing the hub marks everything read. `Esc` closes it.
- **`NotificationSystem.qml`:** the System tab both hubs show: what an update broke, failed units and `.pacnew` files.
- **`NotificationLink.qml`:** the small text links of both hubs (**burn all**, **more**, **reset**). The tabs and switches are the `SettingButton.qml` of the settings hub.
- **`NotificationRules.qml`:** the Rules tab both hubs show: a row per app that notified you or has a rule, with Mute, Popups and a sound.
- **`NotificationStacks.qml`:** the plain hub, a narrow drawer (430 px) with one pile of cards per app. A pile shows its newest card with up to two more peeking out beneath it; **+N more** fans it out into a list, **collapse** stacks it again, **clear** dismisses the app's notifications. No mascot nook here.
- **`NotificationIpc.qml`:** the shell's `notify` IPC target, kept so `qs ipc call notify …` still works; it makes the same calls the hub does.
- **`NotificationDrawer.qml`:** the drawer both hubs slide in from the right: the frame, the shared header and the layout's content. It owns the keyboard (`FocusWalk.qml`): the arrows go between the head and the notifications, and the foot names the keys of what has the focus ([`panels.md`](panels.md#keys)). A popup never takes the keyboard.
- **`NotificationRope.qml`, `NotificationNook.qml`:** the talisman hub's pieces: one app's rope with its talismans, and the side column with the mascot nook.
- **`NotificationPile.qml`:** the stacks hub's piece: one app's pile, collapsed or fanned out.
- **`NotificationHeader.qml`:** the header both hubs share: title, counts, the Do Not Disturb pill, a gear that opens the settings hub on Notifications, **Clear all** and the close button. Each hub decides how its notifications leave on **Clear all**.

## Motion

Both looks follow the system animation level, set in the settings hub (`SUPER + SHIFT + W`, Animations) and stored in `anim.json`:

- **`full`:** everything moves. Talismans glitch in and burn; the ones left on a rope slide into the gap, a rope eases to its new height and folds away when its last talisman goes, and a new newest app moves its rope to the top. Piles fan out card by card and close up when one goes. Popups below one that leaves slide up.
- **`reduced`:** the same, about a third shorter, with ink instead of glitch and fire.
- **`minimal`:** no motion; changes apply at once.

The animation speed (`fast`, `normal`, `smooth`) scales every duration, as it scales Hyprland's curves. The board and the piles are list models updated in place (`syncModel` in `NotificationCenter.qml`), so a change moves only what changed: the other talismans keep their state and do not replay their arrival. The board has talismans only while the drawer shows: opening it builds a screenful at once and the rest a few per frame, so a full history of 200 neither holds the drawer up nor costs memory behind a closed one. **Clear all** burns the board (or slides the cards out) before it removes what was there at the click; a notification that arrives during the animation stays. A pile's **clear** removes the whole pile, collapsed or not.

## Swipe to dismiss

Drag a talisman or a card to the left: it follows the pointer and fades. Let go past a third of its width, or flick it, and it flies off (a talisman burns, or bleeds away as ink); short of that it springs back. A drag to the right does nothing. In the hub a drag that starts on the body text selects text instead, so start it on the side strip, the header or an empty part of the card.

## Layout

Two looks share one state, so switching keeps the history, the count and Do Not Disturb:

- **`talismans`:** the paranormal board and talisman popups.
- **`stacks`:** the plain hub and plain card popups. Its cards take their shape from the active theme: `glass` (rounded, slightly translucent), `ledger` (an accent strip and a flat offset shadow) or `shrine` (chamfered corners). The shape is the theme's `ui.layout`; your own choice is saved per theme as `layout` in `~/.config/kaiki/ui.json` ([`theme.md`](theme.md#per-theme-look-uijson)), set by **Card shape** in Settings → Notifications (shown while `stacks` is chosen; `R` on it goes back to the theme's shape) or `kaiki theme ui set --layout=shrine`. Talismans have one shape and ignore it.

Without a choice of its own the layout follows the style of the shell ([`desktop.md`](desktop.md#style)): talismans with Kaiki, stacks with Plain. Choose one to keep it whatever the style, such as talismans beside plain windows.

The choice is `"layout"` in `~/.config/kaiki/notifications.json`. kaikid watches the file and tells the shell, so a change applies at once; a file kaikid cannot follow changes nothing. Only the hub of the layout in use keeps views of the notifications:

```bash
kaiki notify layout          # print the layout in force
kaiki notify layout stacks   # or talismans, or follow (the style); other keys in the file are kept
```

A broken `notifications.json` is reported and never overwritten; the layout then follows the style.

## Settings

`~/.config/kaiki/notifications.json` holds the layout, the history switch, the popup settings and the per-app rules. Every key is optional:

```json
{ "layout": "stacks", "history": true, "popup": { "low_ms": 4000, "normal_ms": 7000, "max": 4, "fullscreen": false }, "rules": {} }
```

- **`popup.low_ms`, `popup.normal_ms`:** how long a low and a normal popup stay when the sender names no time, 1000 to 60000 ms. A critical one stays until dismissed.
- **`popup.max`:** how many popups show at once, 1 to 6 (on a low screen, popups that do not fit are reached with the mouse wheel). When one more arrives the oldest leaves the screen; lowering the limit applies to what is showing.
- **`popup.fullscreen`:** whether popups show over a fullscreen window. Off by default: they wait in the hub while the focused monitor shows one, with their sound and the unread count on the bar. Critical ones show either way; a transient one, which the hub does not keep, is dropped, as with Do Not Disturb. A maximized window does not count.

The settings hub's **Notifications** section (`kaiki ui settings notifications`, or the gear in the notification hub's header) edits them, with a Do Not Disturb switch and a link to the Rules tab. The command line reaches the same fields:

```bash
kaiki notify settings                          # print the settings in force
kaiki notify settings --popup-low=2000 --popup-max=2
kaiki notify settings --layout=stacks --history=false --popup-normal=10000
kaiki notify settings --reset                  # back to the defaults; the rules are kept
kaiki notify --dry-run settings --popup-max=2  # print the result, write nothing
```

Both go through `v1/notify.settings`: without params it answers the settings in force with the choice behind the layout (`layout_choice`, which may be `follow`), their `defaults`, the `layouts` and the `ranges`; with a patch (`layout`, `history`, `popup.low_ms`, `popup.normal_ms`, `popup.max`, `reset`) kaikid changes only the fields named, keeps every other key of the file, and answers the same way (see [`protocol.md`](protocol.md#settings-writes-are-patches)). The command writes the file itself when kaikid is not running. kaikid follows the file, so an edit by hand reaches the popups at once, as the `settings` event of the `notify` topic; the event is sent when the settings changed, not for each write of the file.

Every writer of the file (kaikid for the two hubs, and `kaiki notify layout`, `rule` and `settings`) changes it under one lock, an advisory `flock` on `~/.config/kaiki/` itself, so no lock file appears. Two changes made at the same moment from the hub and from a script both land. An editor does not take the lock: a save from one replaces what was written since it opened the file.

A number past its range in a file edited by hand is held to the range. A `"popup"` that is not an object of whole numbers, like a file that is not JSON, is an error: the settings in force stay, the hub's section says so, and nothing overwrites the file.

## Per-app rules and sounds

Each app can have a rule, set on the hub's **Rules** tab (`律` among the talisman hub's plaques, a second tab in the stacks hub) or with `kaiki notify rule`:

- **Mute:** the app's notifications go to the hub already read, marked `󰂛`, with no popup, no sound and no count on the bell, and they are never stored on disk.
- **Popups off:** they count on the bell and play their sound, but stay off the screen.
- **Sound:** played for each new notification in place of the sound of its urgency, at most once per 500 ms for one app, not for a sender's updates to one (a download's progress), and not during Do Not Disturb. A name from the sound theme (`message-new-instant`, `bell`, `complete`; looked up in the active theme, the themes it inherits and `freedesktop`) or an absolute path; kaikid plays it with `pw-play`, else `paplay`, at the volume of `kaiki sound volume`, and not at all after `kaiki sound off`. On the Rules tab a click on the sound chip steps through a short list and plays the new one; `▶` plays it again.

The sound `silent` plays nothing: no tone of KaikiDE and none the app hands over; a critical one still makes the urgency's sound. `none` removes the rule sound. An app without a rule sound gets the sound it sends with the notification (the `sound-file` hint, else `sound-name`; Telegram sends its own tone), under the switches of the urgency's sound; without one, or when the file cannot be found, the sound of the notification's urgency. KaikiDE says it supports `sound`, so an app such as Telegram leaves the playing to it, and rules, Mute and Do Not Disturb hold for that sound too. An app that ignores this and plays a sound by itself has to be silenced in its own settings. A sender's `suppress-sound` hint silences all of these; the events, their switches and the theme are in [`sound.md`](sound.md).

Critical notifications break through every rule, as they break through Do Not Disturb; only the sound still applies. Rules match the app key: the desktop entry when the sender gives one, else the app name, in lowercase.

They live under `"rules"` in `~/.config/kaiki/notifications.json`, by app; `"popup"` is written only when off:

```json
{ "rules": { "telegram": { "mute": true }, "firefox": { "popup": false, "sound": "complete" } } }
```

kaikid follows the file, so a hand edit applies at once; a broken `"rules"` value is reported in its log and the rules in force stay.

## System problems

The hub's **System** tab (`系` among the talisman hub's plaques, a third tab in the stacks hub, with the count of problems) lists:

- **Parts of KaikiDE an update broke:** Quickshell built for another Qt, hyprimate built for another Hyprland. A click on **repair** repairs them, see below.
- **Failed systemd units**, system and user. A click opens a terminal with `systemctl status` and the unit's journal for this boot (`kaiki notify unit [--user] <name>`).
- **`.pacnew` files** an update left in `/etc`, newest first. A click opens a terminal with the diff between the file in use and the new one (`kaiki notify pacnew <file>`); merge with `sudo pacdiff`.

kaikid asks systemd every minute and walks `/etc` again whenever `/var/log/pacman.log` changes, so no pacman hook is needed; a listed `.pacnew` that was merged and removed leaves the list on the next minute, and **check now** asks systemd and walks `/etc` at once. If systemd does not answer for a scope, the tab says so instead of "all quiet". A unit that fails or a `.pacnew` file that appears while kaikid runs is also announced with a notification from **System** (app key `kaiki-system`, so a rule can quiet it): a unit at most once an hour, so one that keeps failing does not fill the history, and more than three units failing together as one notification. Problems already there when kaikid starts, or when a scope first answers, are only listed.

### The Repair button

kaikid asks [`scripts/repair.sh --list`](deploy.md#repair) at start, after pacman has run (not in the middle of a transaction) and every minute while something is broken. A new fault is announced from **System** with a **Repair** button, also one that was there before kaikid started, because most updates end with a restart. A fault only you can repair, such as one that needs `sudo pacman -Syu`, comes without the button and says what to do.

The button, and **repair** in the tab (`v1/notify.repair`), run the script as the user unit `kaiki-repair`, so it goes on when kaikid restarts; its output is in `journalctl --user -u kaiki-repair`. The build runs as you. Only the install needs the password, which the polkit agent of the desktop asks for in a window: once, or twice when build tools are missing. Without an agent the script opens in a terminal instead. A notification says how it went; after a failure it has **Try again**.

kaikid finds the script in `lib/kaiki/repair.sh` beside its `bin` directory (`KAIKI_REPAIR_SCRIPT` names another); without it there is no check. No password is ever stored, and no rule lets packages in without one.

Notifications about the system (critical ones, kaikid's own, and those from systemd, the journal, pacman and other updaters, upower, udisks or the kernel) get **terminal** next to **copy**: it opens a terminal with the full text and the journal two minutes either side of that moment (`kaiki notify show <id>`). Terminals are kitty running `kaiki notify … --pager`, which pages with `less` (or waits for Enter), in a scope of their own via `systemd-run --user --scope` so a kaikid restart does not close them; the class `kaiki-terminal` is there for your own window rules. Control characters in the sender's text are dropped before printing. kaikid opens only what it listed: a unit or file outside the report, or an unknown notification, is refused.

## History on disk

kaikid keeps the history in `~/.local/state/kaiki/notifications.json` (`$XDG_STATE_HOME`), so the hub survives a restart or a reboot. It writes a second after a change and once more when it stops. What is kept is bounded: the last 200 notifications and at most 7 days, text only (app, summary, body, urgency, time, read), each cut to about 4 KB, so the file stays under about 1 MB. Images are not kept, and neither are the sender's buttons or the reply field: after a restart there is no sender to answer them. Transient notifications are never stored. The file is readable by you only (`0600`).

`"history": false` in `~/.config/kaiki/notifications.json` keeps the history in memory only: kaikid deletes the file and stops writing it, at once, without a restart. A file kaikid cannot read is moved aside to `notifications.json.broken` and the history starts empty. That copy holds messages too, so it is deleted under the same rules: with `"history": false`, and 7 days after it was last written.

Notification ids are not kept either. Each start of kaikid counts on from the seconds since 2026-01-01, so an id an app still holds from before a restart never belongs to another app's notification.

## Do Not Disturb

While it is on, popups stay hidden (turning it on also hides the ones on screen) but the history still fills; critical notifications break through. kaikid keeps it in `~/.local/state/kaiki/dnd.json` (`$XDG_STATE_HOME`), so it survives a kaikid restart and a reboot: it stays on until you turn it off. It is state, not a setting, so a pack never carries it.

## Commands

```bash
kaiki notify [--dry-run] toggle|open|close   # the hub; SUPER + N runs toggle
kaiki notify [--dry-run] clear               # dismiss everything
kaiki notify [--dry-run] dnd [on|off|toggle] # Do Not Disturb; the bell's right click runs toggle
kaiki notify [--dry-run] layout [talismans|stacks] # the hub's look, saved in notifications.json
kaiki notify [--dry-run] settings [--json] [--layout=…] [--history=true|false] [--popup-low=<ms>] [--popup-normal=<ms>] [--popup-max=<n>] [--popup-fullscreen=true|false] [--reset]
kaiki notify rules                           # list the per-app rules
kaiki notify show [--pager] <id>             # a notification and the journal around it
kaiki notify unit [--user] [--pager] <name>  # a unit's status and journal
kaiki notify pacnew [--pager] <file.pacnew>  # the diff against the file in use
kaiki notify [--dry-run] rule <app> mute|unmute|reset
kaiki notify [--dry-run] rule <app> popup on|off
kaiki notify [--dry-run] rule <app> sound <name|/path|silent|none>
kaiki waybar notify                          # one JSON line for the Waybar bell
```

A bare `kaiki notify dnd` switches Do Not Disturb when a bar or a keybind runs it, and only shows the state in a terminal.

Each `kaiki notify` command but `layout`, `settings`, `rules` and `rule` is one `v1/notify.*` call to kaikid, and fails with a hint when kaikid is not running; those four edit `notifications.json` and work without kaikid (`settings` goes through kaikid when it runs). `kaiki waybar notify` prints what `v1/notify.bar` returns: the bell glyph with the unread count, `alt` (`none`, `unread`, `dnd`) and the classes `unread`, `critical` and `dnd` for `style.css`. With kaikid down it prints the bell with `alt` `off`, never a stale count; the bell does not need the shell. Waybar runs it once and again on signal 11 (`SIGRTMIN+11`), so nothing polls.

## Switching it off

`kaiki feature off notifications`, or Parts in the settings hub, takes the
popups, the hub, its keybind, its settings section and the bell on the bar.
`kaiki notify …` then names the part and exits with 3.

- **Another daemon can take over at once.** kaikid gives up
  `org.freedesktop.Notifications` before it answers. KaikiDE does not
  install one or start it at login; a daemon that D-Bus can activate starts
  with the first message, from KaikiDE or any other program. Parts says who shows notifications now, or that
  nobody does; `kaiki feature off notifications`, run again, says it too.
- **KaikiDE's own messages** (reminders, the Pomodoro timer, system problems)
  go over the session bus to that daemon. A button would reach nobody there, so
  the message about a broken part gives the command to run instead. While no
  daemon runs, reminders and system problems are tried again until one does; a
  message of the timer is lost. `kaikid`'s log says so.
- **What stays:** the history, the rules, the settings and Do Not Disturb. Do
  Not Disturb does not hold back sounds while the part is off, as nothing could
  switch it off then.
- **Back on,** kaikid takes the name again. While the other daemon still holds
  it, kaikid tries every 5 s: stop that daemon first.

## Upgrading from SwayNC

Only one program can own `org.freedesktop.Notifications`. A fresh install starts no SwayNC, but a config written before 0.3 still does, and then kaikid cannot take the name (it keeps trying, and says so in `journalctl --user -u kaikid`). Remove `hl.exec_cmd("swaync")` from `~/.config/hypr/hyprland.lua`, point `SUPER + N` at `kaiki notify toggle` in `keybinds/system.lua`, and use the `custom/notification` module of the default `waybar/config.jsonc`; then `sudo pacman -Rns swaync`. The SwayNC theme target still themes SwayNC while it is installed. `kaiki diag health` lists the shell (`qs -c kaiki`) among the daemons.

## What comes next

The notification hub is complete for v0.3; the nook is reserved for a future mascot.
