# Apps hub

The apps hub takes the place of the Waybar tray. It holds what runs in the
background (the tray's apps, with their menus) and the open windows by
workspace. The `󰀻` button at the right end of the bar and `SUPER + Tab` open
it; `kaiki ui apps` toggles it from a script. Its layer namespace is
`kaiki-apps-hub` (blurred like the notification hub). Without Hyprland or
kaikid it says so in place of the windows.

## Two layouts

The hub follows the notification layout (`kaiki notify layout`), so the two
hubs keep one style:

- **`talismans`: the kamidana.** A household shrine shelf. Each background app
  hangs as an ema, a wooden votive plaque, from a sacred rope with paper
  streamers. The workspaces stand below as torii gates holding their windows'
  icons; the current one is lit, and an empty one shows `空`.
- **`stacks`: plain.** A filter field and two tabs, Background and Windows,
  with one row per app or window. A background app's menu opens inside its
  row.

## What a click does

| Where | Click | Right click | Middle click |
|---|---|---|---|
| Background app | opens the app (an app that is only a menu opens its menu) | its menu | |
| Workspace gate (kamidana) | switches to it | | |
| Window | focuses it | | closes it (kamidana) |
| `✕` on a window row (plain) | closes it | | |

The menus are the apps' own (DBusMenu, read through Quickshell's
`QsMenuOpener`), drawn in the theme; a submenu opens in place with a row to go
back. `Esc` closes an open menu, then the hub; a click outside closes it too. In the plain layout the filter has the keys: `Enter` picks the first match, `Tab` switches tabs.

An app whose icon the icon theme does not have gets a generic icon, or the first
letter of its name (`AppIcon.qml`).

## Where the data comes from

- **The tray** is read by the shell itself through
  `Quickshell.Services.SystemTray`, so a tray icon appears and disappears
  without kaikid.
- **The windows** come from kaikid (`internal/apps` over `hypripc`):
  `v1/apps.windows` returns `{ active, count, workspaces: [{ id, name,
  windows: [{ address, class, title }] }] }` with workspaces 1–10 always
  listed, then any other workspace with windows, special workspaces last. The
  shell's own surfaces are left out. `v1/apps.focus` and `v1/apps.close` take
  `{ address }`, `v1/apps.workspace` takes `{ id }`; each acts only on a window
  or workspace the list holds, so the socket cannot close or focus anything
  else. While the hub is open, Hyprland's window and workspace events refresh
  it.

Without the shell, or with `kaiki ui --mode=fast apps`, rofi's window switcher
(`rofi -show window`) stands in for it.
