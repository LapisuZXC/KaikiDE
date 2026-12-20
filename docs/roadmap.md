# Roadmap

Where KaikiDE is heading. What it is and what sets it apart from HyDE is in [ADR-0008](adr/0008-de-inspired-by-hyde.md); finished work is in [`CHANGELOG.md`](../CHANGELOG.md). `v0.1.0`, the first public release, is out.

Every item must hold on a **fresh install**, not only on an existing setup: the clean-Arch Docker job and `--dry-run` with an empty `HOME` are the checks.

## Now: `v0.2`, config, language and OSD

- **One config story.** Settings live in `~/.config/kaiki/`, one JSON file per feature (`anim.json`, `fonts.json`, `overlay.json`, …); YAML goes away (`targets.yaml`, `local.yaml` become JSON). State moves to `~/.local/state/kaiki/`: the active theme and wallpapers (`state.json`), pomodoro, calendar. `~/.cache/kaiki/` keeps only what can be rebuilt. A new `default_theme` setting picks the theme on a fresh install. On first run the old files are copied to the new places, never deleted; a later release removes the old copies.
- **Language menu.** Clicking the language button opens a list instead of cycling. With `fcitx5` running it lists and switches fcitx5's input methods (so Japanese through `fcitx5-mozc` shows up); without it, the xkb layouts through `hyprctl`. The bar shows the current method from the same source.
- **OSD.** A Quickshell OSD for brightness and volume keys. The brightness cell leaves Waybar.
- **Add-on packs by URL.** `kaiki pack apply <git-url>` installs a pack from its repository, the way `kaiki theme import` does for themes.

## `v0.3`: notifications

KaikiDE's own notification hub in Quickshell replaces SwayNC.

- **Design.** Of the three prototypes (timeline, stacks, paranormal), the paranormal one is the hub: each notification is an ofuda talisman on a rope per app, with a glitch on arrival and a burn on dismiss (ink bleed in light themes), and a spot kept for the future mascot. A simplified stacks layout (one pile per app that fans out) is the plain alternative. Glitch and burn need shader effects in Quickshell.
- **Features.** Popups with urgency timeouts; history grouped by app; Do Not Disturb that critical notifications break through, with an unread counter on the bar; actions and replies; images; per-app rules and sounds in `~/.config/kaiki/notifications.json`; long text that expands, can be selected and copied, with clickable paths and links.
- **History on disk, bounded.** `~/.local/state/kaiki/notifications.json`: the last 200 notifications and at most 7 days, text only (no images), at most 4 KB each, roughly 1 MB in all; muted and transient notifications are not stored; `"history": false` keeps it in memory only.
- **System problems.** An "Open in terminal" action shows the full text with the journal around that moment; a "System" tab lists failed systemd units and new `.pacnew` files after an update. No pacman hook.

## `v0.4`: hubs and motion

- **Apps hub instead of the tray.** Background apps from the tray as tiles with their menus, and open windows by workspace. One bar button and a key open it.
- **Motion.** Panel and hover transitions in all QML surfaces, timed by a theme token.
- **Showcase animation.** Theme switches with `hyprimate` animations and the hubs opening, recorded once the hubs are new; `scripts/showcase/showcase.sh gif` records it through OBS.

## `v0.5`: a configurable core

KaikiDE should work as a framework for a rice: everything a user sees can be traced to a file and changed without forking.

- **Transparency.** Show where each effective value comes from; document every knob.
- **Sound feedback.** A configurable sound theme for desktop events, each event on or off on its own.
- **One settings hub.** A `kaiki ui settings` surface with Theme as the first tab, plus a clear rule for which surfaces stay in rofi (power, Wi-Fi).
- **Core vs personal config.** Optional Obsidian integration for the calendar (fix the calendar bind that opens Obsidian). Move `activate-linux` and the prototype migration shims out of the core. Turn personal app targets into examples. Drop the legacy `kaiki deploy pack` in favour of `kaiki pack`.
- **Extension points.** Plugins that add hub tabs or bar buttons, shaped by what the add-on packs turn out to need.
- **Compatibility.** A Hyprland version check in `kaiki diag health` and a CI job that builds `hyprimate` against the current Arch Hyprland.

## Add-on packs, in parallel

Each lives in its own repository in the `kaiki pack` format, has its own versions, and installs with `kaiki pack apply <git-url>`.

- **Japanese pack** (after `v0.2`, which brings the language menu): `fcitx5` with `fcitx5-mozc` and a starter config, `noto-fonts-cjk`, screen OCR with `tesseract` (`jpn`, `jpn_vert`), `mcomix` for manga and `foliate` for light novels. Later: `manga-ocr` and a pop-up dictionary.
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
