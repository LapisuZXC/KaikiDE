# Roadmap

Where KaikiDE is heading. What it is and what sets it apart from HyDE is in [ADR-0008](adr/0008-de-inspired-by-hyde.md); finished work is in [`CHANGELOG.md`](../CHANGELOG.md). `v0.1.0`, the first public release, is out.

Every item must hold on a **fresh install**, not only on an existing setup: the clean-Arch Docker job and `--dry-run` with an empty `HOME` are the checks.

## Now: `v0.2`, the bar and the hubs

Fewer small targets on the screen edge, more hubs that are easy to hit.

- **A leaner bar.** Drop the brightness cell from Waybar; brightness stays on the keys.
- **Notification hub.** Ship KaikiDE's own SwayNC config (today only its style is shipped) without the volume and brightness sliders. Then rework the hub itself, which feels plain: brainstorm the design first. The first concrete piece is configurable notification sounds.
- **Tray as a hub.** Replace the tray icons at the screen edge with a hub of running and background apps, so nobody has to aim at a 15-pixel icon.
- **Language menu.** Clicking the language button opens a list of layouts instead of cycling through them, including Japanese input through `fcitx5-mozc`.
- **Showcase animation.** A short clip for the README: theme switches with `hyprimate` animations and the hubs opening. `scripts/showcase/showcase.sh gif` records it through OBS.
- **Motion.** Panel and hover transitions in all QML surfaces, timed by a theme token.

## Next: `v0.3`, a configurable core

KaikiDE should work as a framework for a rice: everything a user sees can be traced to a file and changed without forking.

- **Configurability and transparency.** Expose and document every knob under `~/.config/kaiki/`, show where each effective value comes from, and keep stable extension points for configs built on top of KaikiDE.
- **Sound feedback.** A configurable sound theme for desktop events (notifications, theme switch and others), each event on or off on its own.
- **One settings hub.** A `kaiki ui settings` surface with Theme as the first tab, plus a clear rule for which surfaces stay in rofi (power, Wi-Fi).
- **One config story.** All user config under `~/.config/kaiki/` (move `overlay.json` out of `~/.cache`); drop the legacy `kaiki deploy pack` in favour of `kaiki pack`.
- **Core vs personal config.** Optional Obsidian integration for the calendar (fix the calendar bind that opens Obsidian). Move `activate-linux` and the prototype migration shims out of the core. Turn personal app targets into `targets.yaml` examples.
- **Compatibility.** A Hyprland version check in `kaiki diag health` and a CI job that builds `hyprimate` against the current Arch Hyprland.

## Add-on packs

Optional, in their own repositories, pulled in by `kaiki` the way theme repositories are.

- **Japanese pack.** Japanese layout and `fcitx5-mozc` setup, OCR, manga and light novel readers; the full list is still open.
- **Neovim config.** A KaikiDE Neovim config in its own repository (today KaikiDE ships only the `kaiki` colorscheme), with work on the config itself, such as integrations with AI coding agents (Claude Code, agy, Codex).

## Later

- **Original fastfetch logos for every theme.** Yomi has one; Kage and Shiro still use Pepper&Carrot sketches.
- **A themed `hyprimate` animation** of KaikiDE's own.
- **A mascot.** First the concept and where it appears. Ideas: it comes with notifications and sits in a hub where you can interact with it; it peeks from behind the screen edge when idle or shows up on the desktop; it answers in a natural-language assistant chat.
- **Paranormal events.** Optional, purely visual, and easy to turn off: glitches, oddities, anomalies, fog.
- A theme repository or gallery where people share `.kaiki-theme.tar.gz` bundles.
- `fish` and `zsh` integration next to `bash`.
- Further theme targets; `greetd` automation; a palette editor in the UI.
- Arch-based distros (EndeavourOS, CachyOS) verified in CI.
- `fast` mode stays a keyboard fallback; it is not meant to match every `pretty` surface.

## Install profiles

The core ships portable profiles only; personal workflow profiles belong in a separate config pack built on top of KaikiDE:

- **`base`:** the desktop itself: `hyprimate` (auto-build with ABI fallback), theme engine, `kaikid`, TUI, and terminal setup (`kitty`, `tmux`, `nvim`). Language and ML toolchains are out of scope.
- **`extras`:** optional add-ons.
