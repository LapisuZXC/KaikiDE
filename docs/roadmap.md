# Roadmap

Where KaikiDE is heading. What it is and what sets it apart from HyDE is in [ADR-0008](adr/0008-de-inspired-by-hyde.md); finished work is in [`CHANGELOG.md`](../CHANGELOG.md). The latest release is `v0.2.0`: config by XDG, the language menu, the OSD and add-on packs by URL.

Every item must hold on a **fresh install**, not only on an existing setup: the clean-Arch Docker job and `--dry-run` with an empty `HOME` are the checks.

## Now: `v0.3`, notifications

KaikiDE's own notification hub in Quickshell replaces SwayNC.

- **Done:** kaikid is the notification daemon and the shell draws it ([`notifications.md`](notifications.md), [ADR-0010](adr/0010-kaikid-notification-daemon.md)); the history is kept on disk, bounded (200 notifications, 7 days, text only, 4 KB each; `"history": false` keeps it in memory); per-app rules (mute, no popup, a sound) on the hub's Rules tab and with `kaiki notify rule`; a System tab with failed units and `.pacnew` files, and "terminal" on system notifications for the full text and the journal around it. There are talisman popups with urgency timeouts, the paranormal hub with a rope per app and the mascot nook, Do Not Disturb that critical notifications break through, the unread count on the Waybar bell, actions, inline replies, images, and long text that expands, can be selected and copied, with clickable paths and links. Glitch and burn are shaders (ink in light themes).
- **Design.** The paranormal prototype is the hub; the plain stacks layout (one pile per app that fans out, plain card popups) is done as `kaiki notify layout stacks`.

## `v0.4`: hubs and motion

- **Done:** motion in the shell's interactive surfaces (panel swaps fade and rise in, hover and selection colours ease; Hyprland animates surfaces appearing, so the two never stack), timed by the theme's animation token (`anim.intensity`, `anim.speed`) through one `ms()` in `KaikiClient.qml`.
- **Done:** the apps hub in place of the tray ([`apps.md`](apps.md)): background apps with their own menus and open windows by workspace, as a kamidana shrine shelf or a plain list after the notification layout; the bar button and `SUPER + Tab` open it.
- **Showcase animation.** Theme switches with `hyprimate` animations and the hubs opening, recorded once the hubs are new; `scripts/showcase/showcase.sh gif` records it through OBS.

## `v0.5`: a configurable core

KaikiDE should work as a framework for a rice: everything a user sees can be traced to a file and changed without forking.

- **Done:** a Hyprland version check in `kaiki diag health` and a weekly CI job that builds `hyprimate` against the current Arch Hyprland ([`diag.md`](diag.md)).
- **Transparency.** Show where each effective value comes from; document every knob.
- **Sound feedback.** A configurable sound theme for desktop events, each event on or off on its own.
- **Settings writes that lose nothing.** Before the hub grows: `v1/anim.set` and `v1/overlay.set` take partial patches like `v1/theme.fonts_set`, a broken `fonts.json` is an error instead of an empty file, and kaikid rereads `overlay.json` before it writes. Every control in the configuration hub works from the keyboard.
- **One settings hub.** `kaiki ui settings [section]` grows out of today's configuration hub (`SUPER + SHIFT + W`) and covers what KaikiDE lets a user configure: wallpapers, animations, clock and overlays, fonts, notifications, desktop (geometry, cursor, idle timeouts, OSD), calendar, and the files that stay hand-edited, with their paths. The theme menu stays a surface of its own on `SUPER + SHIFT + T`; the hub links to it, and repeats it only if that does not crowd the hub. Plus a clear rule for which surfaces stay in rofi (power, Wi-Fi).
- **Core vs personal config.** Optional Obsidian integration for the calendar (fix the calendar bind that opens Obsidian). Move `activate-linux` and the prototype migration shims out of the core. Turn personal app targets into examples. Drop the legacy `kaiki deploy pack` in favour of `kaiki pack`.
- **Extension points.** Plugins that add hub tabs or bar buttons, shaped by what the add-on packs turn out to need.

## Add-on packs, in parallel

They live together in one shared repository, [`kaiki-theme-extra`](https://github.com/LapisuZXC/kaiki-theme-extra), next to the fan themes: each pack is a folder `packs/<name>/` in the `kaiki pack` format with its own `pack.json` and `pack_version`, and installs with `kaiki pack apply --pack=<name> <git-url>` (`kaiki pack list <git-url>` shows what is there).

- **Japanese pack** (the language menu it needs shipped in `v0.2`): `fcitx5` with `fcitx5-mozc` and a starter config, `noto-fonts-cjk`, screen OCR with `tesseract` (`jpn`, `jpn_vert`), `mcomix` for manga and `foliate` for light novels. Later: `manga-ocr` and a pop-up dictionary.
- **`kaiki-nvim`:** the maintainer's LazyVim config, cleaned of anything personal, with the KaikiDE colors. Improvements and AI agent integrations (Claude Code, agy, Codex) are still to be worked out.

## Any time

- **Original fastfetch logos.** Yomi has one; Kage and Shiro ship as soon as their drawings are ready.

## Later

- **A mascot**, after `v0.3` and `v0.5`. First the concept and where it appears: with notifications and in a hub where you can interact with it; peeking from behind the screen edge when idle, or on the desktop; a natural-language assistant chat.
- **Paranormal events**, after `v0.3`: optional, purely visual and easy to turn off — glitches, oddities, anomalies, fog.
- **A themed `hyprimate` animation** of KaikiDE's own, after `v0.4`.
- A theme repository or gallery where people share `.kaiki-theme.tar.gz` bundles.
- `fish` and `zsh` integration next to `bash`.
- Further theme targets; `greetd` automation; a palette editor in the UI.
- Arch-based distros (EndeavourOS, CachyOS) verified in CI.
- `fast` mode stays a keyboard fallback; it is not meant to match every `pretty` surface.

## Install profiles

The core ships portable profiles only; personal workflow profiles belong in a separate config pack built on top of KaikiDE:

- **`base`:** the desktop itself: `hyprimate` (auto-build with ABI fallback), theme engine, `kaikid`, TUI, and terminal setup (`kitty`, `tmux`, `nvim`). Language and ML toolchains are out of scope.
- **`extras`:** optional add-ons.
