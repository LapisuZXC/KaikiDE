# ADR-0013: Config Packs Have Receipts

- **Status:** Accepted
- **Date:** 2026-12-24
- **Decided by:** the maintainer
- **Amends:** [ADR-0007](0007-hyde-deploy-packs-lock-and-quickshell-overlays.md), decision 2 (config packs)
- **Related:** [ADR-0008](0008-de-inspired-by-hyde.md), [ADR-0009](0009-xdg-config-state-cache.md)

## Context

ADR-0007 made packs idempotent and gave each file a merge rule, replace or additive, but nothing recorded which pack a file came from. So two packs could replace each other's files without a word, nobody could list what was installed, and a rollback put whole files back over edits the user had made since. A snapshot cannot fill the gap: it describes one run, not a pack, and it is deleted once it is used.

pacman and the dotfile managers that remove cleanly solve this the same way: a file has an owner, and a stored hash tells whether the user changed it.

## Decision

1. **One receipt per pack,** a JSON file in `~/.local/state/kaiki/packs/`. It names the files the pack wrote, their hashes and a saved copy of what each replaced. It is written as `pending` before the first file and as `installed` after the last, so an interrupted apply is visible and is finished by applying again.
2. **One owner per file.** This narrows ADR-0007's "replace": a pack replaces the user's file, as before, but another pack's only with `--take-over`.
3. **Shared files have no owner.** The package lists are merged from the user and every pack, and the bar file is generated from all plugins. A pack adds to them and never owns them.
4. **Installed packs are adopted by applying them again.** There is no separate command.
5. **A rollback includes the receipts** and keeps the pack files the user changed. KaikiDE's own rewrites, a theme switch above all, are recorded in the write ledger and are no edit; a change made in the settings hub is one. Exempting `anim.json` and `overlay.json` altogether was rejected, as it would lose real edits. A run cannot be undone from under a later one that changed the same pack files: any order that is allowed leaves receipts that are true.
6. **A receipt that cannot be read is reported and left alone.** It may be damaged or from a newer KaikiDE, and it may be the only record.
7. **Boundaries.** `internal/receipt` reads and writes records and knows nothing of packs' contents. `internal/deploy` plans and executes. Reloading Hyprland stays in `internal/app`.

## Consequences

- A pack can later be removed, switched off or upgraded without guessing; none of that exists yet.
- Two packs that ship the same file, a font or a cursor theme for example, conflict even when the files are identical.
- Undoing an older snapshot is sometimes refused where it used to work.
- Snapshots from before receipts say less. Where they cannot tell an edit from KaikiDE's output, the file is kept.
- The state directory grows by a copy of every file a pack replaced.
