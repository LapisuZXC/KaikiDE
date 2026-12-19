# ADR-0004: Rice-first priorities

- **Status:** Superseded (accepted 2026-12-14).
  - Product identity and value order are replaced by [ADR-0008](0008-de-inspired-by-hyde.md).
  - The toolkit evaluation in decision 5 and the "Under review" items were resolved by [ADR-0006](0006-quickshell-pretty-ui-and-templates.md) and [ADR-0007](0007-hyde-deploy-packs-lock-and-quickshell-overlays.md).
  - **Still in force:**
    - two UI modes, `pretty` and `fast`;
    - resource numbers as ceilings;
    - prior art first;
    - English as the project language.
  - **Not implemented:** choosing the UI mode in config. Only `kaiki ui --mode` exists.

## Context

Phases 0–4 were driven by numeric goals: daemon RSS of ~8–14 MB, 0 MB for idle UI, cold start well below the `v0` prototype's 180–450 ms. Visual quality had no measurable criterion, and every phase was "done" once `make check` and `--dry-run` passed. As a result, the implementation consistently traded looks for memory:

- desktop overlays render text with a custom pure-Go Wayland client and bundled Latin Modern fonts instead of the user's system fonts;
- keyboard menus, including the polished `v0` GTK shortcut reference, moved to a terminal TUI;
- theme targets are hard-coded Go writers, so tweaking one app's colors requires a rebuild.

ADR-0001 rejected a GTK4-everywhere design to save roughly 20–30 MB on a machine with 14 GB of RAM. The maintainer has since clarified that KaikiDE is primarily a rice: how it looks and feels matters more than those megabytes. The project is also planned to be open-sourced.

## Decision

1. **Priority order:** looks and feel → usability → responsiveness → resource budget → maintainability. Higher wins on conflict (see `AGENTS.md`).
2. **Resource numbers become ceilings,** set per component after measuring on real hardware, not goals to minimize.
3. **Two UI modes, chosen in config:** `pretty` (graphical surfaces via `kaiki-ui`) and `fast` (keyboard TUI in a floating terminal). Hotkeys call one command, which opens the frontend selected by config. If `kaiki-ui` is not built, `pretty` falls back to `fast`. Surfaces with both versions: shortcut reference (`keybinds`), calendar with Pomodoro, clipboard. Whether `power`, `wifi`, and `theme` get graphical versions is open.
4. **`v0` parity:** each replaced surface must look at least as good as its `v0` counterpart, confirmed by the maintainer.
5. **Prior art first:** before building a component, evaluate existing tools. In particular, before further UI work, evaluate widget frameworks (Quickshell, AGS, eww) against GTK4 via `gotk4`, and template-based theme generators (`matugen`, `wallust`, tinted-theming) against the current Go theme targets.
6. **English** is the primary language for UI, code, and docs.

## What stays

The domain core is UI-independent and remains: `calendar` (Daily Notes, Pomodoro), `kaikid`, the `kaiki.sock` protocol, `anim`/`hyprimate`, `assets`, `diag`, theme orchestration, and the `menu` domain behind its `Picker` seam. ADR-0002 and ADR-0003 are unaffected.

## Under review

- `platform/wlshm` + `internal/overlay`: custom font rendering versus a toolkit with system fonts.
- The TUI as the only frontend for menus: it becomes the `fast` mode.
- Theme targets as Go code versus user-editable templates.

## Consequences

- **Plus:** the project optimizes for what the maintainer actually wants; fewer custom components to write and maintain.
- **Cost:** some Phase 2–4 code may be replaced; more toolkit dependencies on the UI side; resident memory may grow within the agreed ceilings.
