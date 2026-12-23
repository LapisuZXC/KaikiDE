# ADR-0005: Config Ownership & Non-Destructive Overrides

- **Status:** Accepted
- **Date:** 2026-12-16
- **Related:** [ADR-0004](0004-rice-first-priorities.md), [theme](../theme.md)

## Context

Users install KaikiDE onto existing Arch + Hyprland setups or maintain custom user dotfiles alongside KaikiDE. Unconditionally overwriting shared configuration files (such as `hyprland.lua`, `qt5ct.conf`, `qt6ct.conf`, or `kdeglobals`) destroys unrelated user preferences (`[Fonts]`, file dialog state, personal keybinds, and custom rules).

Additionally, open-source core KaikiDE must remain neutral and portable rather than shipping personal hobby workflows (`reading`, `jp`, `drawing`) as first-party install profiles.

## Decision

1. **Generated snippets live in `~/.config/kaiki/generated/*`:**
   Where a target application supports file inclusion, KaikiDE writes generated theme and animation fragments under `~/.config/kaiki/generated/` and injects at most a single-line include/source reference into the user's primary config. User-managed configs are never wiped wholesale.
2. **Non-destructive merging on shared INI/JSON files:**
   When a toolkit requires modifying a shared configuration file directly (e.g., `qt5ct.conf`, `qt6ct.conf`, `kdeglobals`), KaikiDE parses existing INI sections and updates only Kaiki-owned sections/keys (`[Appearance]` theme keys in QtCT; `[General]` scheme/accent keys, `[Icons]`, and `[Colors:*]` in `kdeglobals`), preserving all unrelated sections and user keys intact.
3. **Core profiles (`base`, `extras`) vs. personal configuration:**
   The core repository defines only two install profiles: `base` (core desktop, theming, WM integration, daemon, and TUI) and `extras` (optional add-ons such as `activate-linux`). Personal hobby profiles (`reading`, `jp`, `drawing`) belong in the user's personal config pack outside the core repo. *(Since 0.5 `extras` is a deprecated no-op: its only add-on, `activate-linux`, left the core under [ADR-0008](0008-de-inspired-by-hyde.md) §4.)*

## Consequences

- Switching themes or applying updates does not erase user fonts or unrelated toolkit settings.
- Core KaikiDE stays clean, portable, and welcoming for external users on Arch Linux.
