# ADR-0014: Base Themes Live in Their Own Repository

- **Status:** Accepted
- **Date:** 2026-12-27
- **Decided by:** the maintainer
- **Related:** [ADR-0008](0008-de-inspired-by-hyde.md)

## Context

KaikiDE had three themes built in, `kage`, `yomi` and `shiro`, and imported a wallpaper for one of them from `kaiki-theme-base`. So the themes of a clean install lived in two places, and a theme could depend on the core without anybody noticing.

## Decision

1. **The core has `kage` alone.** It is the theme of a machine without a network and the one the shell falls back to.
2. **`yomi` and `shiro` live whole in `kaiki-theme-base`,** which `install.sh` imports as before.
3. **Nobody loses a theme in use.** The core keeps the definitions and logos of the two (about 80 KB) and writes one among the user's themes when the machine counts on it. This needs no network.
4. **An import of the same theme is not a conflict.** It adds the files that are missing.

## Consequences

- An install without a network, or with `--skip-theme-repos`, has one theme instead of three.
- The package loses 1.9 MB of wallpapers. After an upgrade `yomi` and `shiro` need one import to have theirs back; until then `kage`'s is shown.
- The installer of 0.4.0 cannot import the new repository, because those themes are built in there. It says so and goes on without `yomi`'s second wallpaper.
- A change to one of the two themes is made in `kaiki-theme-base` and copied to `configs/moved/`. The copies can go when upgrades from 0.4 no longer matter, not before 1.0.
