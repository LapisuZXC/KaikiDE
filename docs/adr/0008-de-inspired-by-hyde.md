# ADR-0008: KaikiDE is a desktop environment inspired by HyDE

- **Status:** Accepted
  - **Amended by** [ADR-0010](0010-kaikid-notification-daemon.md): notifications are first-party since 0.3, with `kaikid` as the daemon. The bar and the launcher stay stock tools.
  - **Amended by** [ADR-0016](0016-eye-launcher-beside-rofi.md): a first-party launcher is an option beside rofi, which stays the default.
- **Date:** 2026-12-18
- **Supersedes:** the product identity and priority order of [ADR-0004](0004-rice-first-priorities.md)
- **Related:** [ADR-0003](0003-hyprimate-abi-fallback.md), [ADR-0005](0005-config-ownership-generated.md), [ADR-0007](0007-hyde-deploy-packs-lock-and-quickshell-overlays.md)

## Context

KaikiDE began as one person's desktop setup and grew into a project that installs a complete, themed Hyprland session on a clean Arch system. The product identity was never restated after that shift. The README, ADR-0004 and `AGENTS.md` describe a personal "rice", while the code installs a whole desktop, so contributors and reviewers could not tell which one they were looking at.

The main reference is [HyDE](https://github.com/HyDE-Project/HyDE). HyDE is a desktop environment built from established tools: waybar, rofi, dunst, awww, hyprlock and kitty. It has its own Hyprland Lua config, a theme ecosystem and an Arch installer. KaikiDE uses almost the same stack, so a user who compares the two on that stack alone has no reason to pick KaikiDE.

## Decision

### 1. Identity

**KaikiDE is a desktop environment for Arch Linux and Hyprland, inspired by HyDE.** "Desktop environment" here means a coherent, themed and managed session built from established tools. It does not mean first-party replacements for the bar, launcher or notification daemon. Naming HyDE as the inspiration credits the project the design follows and sets expectations for users who know it.

### 2. Differentiators

Each one must hold on a fresh install, not only on an existing setup.

- **`hyprimate` physics animations out of the box.**
  - The installer builds the plugin, and the theme chooses the animation style and intensity.
  - An ABI drift after `pacman -Syu` falls back to native curves instead of breaking the session ([ADR-0003](0003-hyprimate-abi-fallback.md)).
  - The plugin itself is a third-party project that anyone can install by hand. KaikiDE's contribution is this integration.
- **Safe to try.**
  - Installing KaikiDE must not put an existing system at risk: by default only packages and the login screen change outside the home directory, and the bootloader, initramfs, kernel command line and `pacman.conf` are never edited.
  - A system-level feature is its own command: plan first, never part of an install, undone by one command. The login screen (`kaiki login`) is the one exception since December 2026: a desktop environment is expected to greet its user, so the installer turns it on. It asks first unless `--yes` is given, `--skip-login` declines it, a login screen the system already has is left alone, `scripts/update.sh` never turns it on, and `kaiki login disable` undoes it. KaikiDE never sets up a session that opens without a password.
  - `kaiki deploy rollback` restores the files deploy wrote. It is not a full undo: [`docs/deploy.md`](../deploy.md#uninstall-and-what-stays-behind) lists what stays. (Reworded in December 2026; the first version promised "fully reversible".)
  - HyDE's installer, by contrast, edits the bootloader, SDDM and `pacman.conf`, and its update path discards local changes.
- **Own surfaces over one daemon.** Settings, theme switching, the keybind reference and the clipboard are Quickshell panels fed by `kaikid` over `kaiki.sock`, not separate scripts.

### 3. Values

When two values conflict, the higher one wins. A trade-off against values 1–2 is recorded in the change's spec.

| # | Value | A change meets it when |
|---|---|---|
| 1 | **Looks** | Every visible surface follows the active theme: palette, fonts, radius and motion, with no hard-coded colors or fonts. The maintainer confirms the result from a screenshot or live use. |
| 2 | **Usability** | Every action is reachable from the keyboard. Every keybind is described and appears in the keybind reference. Defaults work on a fresh install. Layouts fit a `1280×720` logical screen. RU/EN/JP input works in text fields. |
| 3 | **Customizability** | Anything a user may want to change lives in a documented file under `~/.config`: themes, `targets.json`, `theme.json`, templates, keybind modules, `anim.json`, `fonts.json`, `overlay.json` (all JSON, under `~/.config/kaiki`; see [ADR-0009](0009-xdg-config-state-cache.md)). That file survives updates. The settings UI covers appearance (theme, wallpaper, animations, fonts, clock) and writes the same files a user would edit by hand, so there is one source of truth. |

Two guarantees are not traded against the values:

| Guarantee | Requirement |
|---|---|
| **Safe and reversible** | <ul><li>No `sudo` for user configuration.</li><li>Defaults are installed only where no file exists yet.</li><li>A snapshot is taken before any existing file is written.</li><li>Every command that deploys, applies or removes something, or that changes notes or a settings file under `~/.config/kaiki`, supports `--dry-run`. `kaiki theme fonts`, `theme ui`, `theme wallpaper` and `assets import` do not have it yet. A momentary action, seen at once and taken back by the opposite one (the Pomodoro timer, caffeine, showing or hiding the clock, Wi-Fi, dismissing a notification), needs none.</li><li>Shell rc files and session autostart change only with explicit consent: a yes to that question or its own flag, never `--yes`.</li><li>A broken optional component (plugin, theme target) never breaks the session.</li></ul> |
| **Responsive** | <ul><li>Interactive surfaces open without visible delay and never stutter.</li><li>Memory and CPU have per-component ceilings set from measurements. They are ceilings to stay under, not targets to minimize.</li></ul> |

Maintainability follows the guarantees: prefer established tools and libraries to custom code.

### 4. Core and personal configuration

Features that serve one person's workflow leave the core or become opt-in, and live in a separate personal config pack built on top of KaikiDE:

- the `activate-linux` overlay;
- migration shims for the earlier prototype;
- mandatory `oh-my-bash`.

The calendar and Pomodoro stay as a built-in app; their Obsidian Daily Notes integration becomes optional.

## Rejected alternatives

- **Present KaikiDE as a personal setup.** The deploy, rollback and theme machinery would then have no audience. It also contradicts the clean-Arch default install of [ADR-0007](0007-hyde-deploy-packs-lock-and-quickshell-overlays.md).
- **"HyDE-class DE" or "HyDE alternative".** Either reads as a claim of parity with a mature project, or as a competitor pitch. "Inspired by" is accurate and credits the original.
- **First-party bar, launcher and notifications.** This would make KaikiDE a full DE in the GNOME/KDE sense, with a large surface competing against tools that already work. Quickshell is used only where no stock tool fits.
- **`hyprimate` as an optional extra.** The plugin is the one visual feature HyDE does not ship. Without it, KaikiDE loses its main reason to exist.

## Consequences

- The `v0.1.0` release depends on three things:
  - the installer building `hyprimate`;
  - the deploy consent flow;
  - README visuals that show both.
- KaikiDE inherits the plugin's upstream risk. Tracking the pinned `hyprimate` commit, checking its license, and building it against each Hyprland release become maintenance work.
- Hard-coded colors or fonts in QML, and settings that exist only in the UI, count as defects against the values.
