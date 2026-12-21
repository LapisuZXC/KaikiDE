# ADR-0009: Settings, State and Cache by XDG

- **Status:** Accepted
  - **Revised in 0.3:** migration now removes the old cache and data copies once the new file is in place, and packs with YAML from 0.1 are refused (point 4).
- **Date:** 2026-12-20
- **Related:** [ADR-0005](0005-config-ownership-generated.md), [ADR-0007](0007-hyde-deploy-packs-lock-and-quickshell-overlays.md), [ADR-0008](0008-de-inspired-by-hyde.md)

## Context

Up to 0.1, KaikiDE kept files by convenience rather than by kind. The active theme, the Pomodoro timer, the calendar's active vault and the overlay settings lived in `~/.cache/kaiki`, so a routine cache cleanup reset the desktop to its first theme and lost the user's clock settings. Two settings files, `targets.yaml` and `local.yaml`, were YAML while every other one was JSON, and the settings UI cannot write YAML without losing comments anyway. ADR-0008 promises that settings live in documented files under `~/.config` and survive updates.

## Decision

1. **Three directories, by what a file is,** following the XDG Base Directory spec:
   - **Settings** a user edits: `$XDG_CONFIG_HOME/kaiki` (`~/.config/kaiki`), one JSON file per feature (`theme.json`, `anim.json`, `fonts.json`, `overlay.json`, `targets.json`; later `notifications.json` and others).
   - **State** the desktop remembers between runs: `$XDG_STATE_HOME/kaiki` (`~/.local/state/kaiki`): `state.json`, `pomodoro.json`, `calendar.json`, `written.json`.
   - **Cache**, only what KaikiDE rebuilds: `$XDG_CACHE_HOME/kaiki` (`~/.cache/kaiki`).
2. **The active theme is state.** A theme switch writes `state.json`, never a settings file. The setting is `default_theme` in `~/.config/kaiki/theme.json`, used when no state exists yet: a fresh install, or a pack applied on a new machine. It gets its own file because it is the theme feature's setting, as `anim.json` is the animation's; `fonts.json` holds per-theme overrides and is rewritten by the fonts UI.
3. **JSON only.** `targets.yaml` and `local.yaml` become `targets.json` and `local.json`; packs export `pack.json`. YAML is read only to migrate: the parser (`gopkg.in/yaml.v3`) was already a dependency, so reading the old files once costs nothing, while asking every user to convert them by hand would break their targets silently.
4. **Migration copies and never deletes.** On the first `kaiki` or `kaikid` start, `internal/layout` copies each old file to its new place when the new one is missing. It never removes the old copy, so it is idempotent and a downgrade to 0.1 still finds its files. A `--dry-run` command skips it, since a dry run writes nothing. A YAML file that does not parse is left alone with a warning on stderr. Packs exported by 0.1 still apply: `pack.yaml` is read, and YAML settings in them are written as JSON.
   - **Since 0.3** the downgrade path is dropped. Once the new file is in place, migration removes the old copy from the cache or data dir, so the copies 0.2 kept go on the next start; `targets.yaml` and `local.yaml` are the user's own files in `~/.config` and stay. A pack with `pack.yaml`, `local.yaml` or `targets.yaml` is refused with an error that names the file, since applying it without them would drop its manifest or settings silently.

## Consequences

- Clearing `~/.cache` loses nothing a user chose.
- Packs carry settings only; state stays on the machine.
- A YAML parser stays in the binary to convert `targets.yaml` and `local.yaml` for users upgrading straight from 0.1; packs no longer use it.
- `~/.config/kaiki/generated/` (ADR-0005) still mixes generated files with `profile.json`, a record of the deployed profiles; both are rebuilt by `kaiki deploy apply` and are left where Hyprland's config sources them.
