# Roadmap

Where KaikiDE is heading. What it is and what sets it apart from HyDE is in [ADR-0008](adr/0008-de-inspired-by-hyde.md); finished work is in [`CHANGELOG.md`](../CHANGELOG.md).

Every item must hold on a **fresh install**, not only on an existing setup: the clean-Arch Docker job and `--dry-run` with an empty `HOME` are the checks.

## Now: `v0.1.0`, first public release

The goal is a first impression that matches the two promises: physics animations out of the box, and an install that is safe to try.

**Contributors and release**
- Enable GitHub private vulnerability reporting, which `SECURITY.md` relies on.
- Tag `v0.1.0` ([`release.md`](release.md)).

## Next: `v0.2`, a clean core

- **Showcase animation.** A short clip of a theme switch with `hyprimate` animations for the README; `scripts/showcase/showcase.sh gif` records it through OBS.

- **Core vs personal config.** Optional Obsidian integration for the calendar (fix the calendar bind that opens Obsidian). Move `activate-linux` and the prototype migration shims out of the core. Turn personal app targets into `targets.yaml` examples.
- **Motion.** Panel and hover transitions in all QML surfaces, timed by a theme token.
- **One settings hub.** A `kaiki ui settings` surface with Theme as the first tab, plus a clear rule for which surfaces stay in rofi (power, Wi-Fi).
- **One config story.** All user config under `~/.config/kaiki/` (move `overlay.json` out of `~/.cache`); drop the legacy `kaiki deploy pack` in favour of `kaiki pack`.
- **Compatibility.** A Hyprland version check in `kaiki diag health` and a CI job that builds `hyprimate` against the current Arch Hyprland.

## Later

- A theme repository or gallery where people share `.kaiki-theme.tar.gz` bundles.
- `fish` and `zsh` integration next to `bash`.
- Further theme targets; `greetd` automation; a palette editor in the UI.
- Arch-based distros (EndeavourOS, CachyOS) verified in CI.
- `fast` mode stays a keyboard fallback; it is not meant to match every `pretty` surface.

## Install profiles

The core ships portable profiles only; personal workflow profiles belong in a separate config pack built on top of KaikiDE:

- **`base`:** the desktop itself: `hyprimate` (auto-build with ABI fallback), theme engine, `kaikid`, TUI, and terminal setup (`kitty`, `tmux`, `nvim`). Language and ML toolchains are out of scope.
- **`extras`:** optional add-ons.
