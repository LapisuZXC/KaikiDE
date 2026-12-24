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
3. **Shared files have no owner,** but the receipt notes the lines a pack added to the package lists, so a removal can take them out. The package lists are merged from the user and every pack, and the bar file is generated from all plugins. A pack adds to them and never owns them.
4. **Installed packs are adopted by applying them again.** There is no separate command.
5. **A rollback includes the receipts** and keeps the pack files the user changed. KaikiDE's own rewrites, a theme switch above all, are recorded in the write ledger and are no edit; a change made in the settings hub is one. Exempting `anim.json` and `overlay.json` altogether was rejected, as it would lose real edits. A run cannot be undone from under a later one that changed the same pack files: any order that is allowed leaves receipts that are true.
6. **A removal undoes the receipt, not the runs.** Unchanged files go or make way for their `prior`; an edited file stays, or is moved to where nothing loads it when leaving it would keep the pack running. A `config/<dir>` goes or stays whole. A file that was taken over returns to its earlier owner, so packs can be removed in any order. An edit made before the take-over is saved with the pack it was made in: a removed pack leaves no active code, the user's version of it included. The receipt goes last, and a removal that was cut short is finished by running it again.
7. **One run at a time.** Apply, enable, disable, remove and rollback plan from receipts and snapshots, so each holds one lock from reading them to its last write. It is on the directory of the snapshots, apart from the lock of the write ledger, which is taken inside it. The user is asked without the lock, and a plan that changed meanwhile is not carried out.
8. **A receipt that cannot be read is reported and left alone.** It may be damaged or from a newer KaikiDE, and it may be the only record.
9. **Disabling withdraws only code with a place of its own.** A Hyprland file in `user.d` is renamed with a suffix the loader does not take, and plugins go to the disabled set they already had. A pack's `hypr/user.lua`, bar or `hypridle.conf` stays: the session needs a file there, and putting the user's older one back would be a removal, with every question about edits that brings. The report says what stays in force instead. Files are renamed, never copied, and a rollback works from the two receipts and not from saved content, so no edit can be lost by switching.
10. **An upgrade is an apply over a receipt.** What only the older version had goes by the rules of a removal. A file the user edited stays, and when the pack has changed it too, the new version is put in the state directory, as a copy beside the file could be loaded by the app. This replaces the backup and overwrite of before, which undid the user's work on every update.
11. **A record says what KaikiDE did, the disk says what is.** Whether a Hyprland file is on or off is read from the disk whenever a receipt is used, except while a removal or a switch is unfinished, when both places can be right. The write ledger learns only content KaikiDE wrote itself: the hash of a user's edit never enters it, not even when the edit is replaced on request. KaikiDE names its temporary files so that it knows them again, and deletes a leftover only when its content proves whose it is.
    - The strategy `replace` is no exception. It is about the user's file from before the pack; an edit made since is a decision about this pack's file.
    - `hypridle.conf` is edited when a rollback would say so, and KaikiDE's rewrites, known from the write ledger, are no edits.
    - A `config/<dir>` moves to the new version whole or not at all, since its files depend on each other. If the pack did not change it, the user's edits need no decision.
    - The receipt then holds the hash of the version held back, so the file still counts as edited in a later upgrade, a removal and a rollback. While an apply is pending it also holds the hashes being replaced, so a run cut short does not turn the pack's older file into an edit.
    - Taking the pack's version is explicit, `--replace-edited` or `--replace-config`, and keeps the user's.
11. **Boundaries.** `internal/receipt` reads and writes records and knows nothing of packs' contents. `internal/deploy` plans and executes. Reloading Hyprland stays in `internal/app`.

## Consequences

- A pack can be removed without guessing. The same record tells an upgrade what the older version left behind.
- Applying another pack that has the same name counts as an upgrade and removes what the first one had. The plan says so before anything is written.
- Two packs that ship the same file, a font or a cursor theme for example, conflict even when the files are identical.
- Undoing an older snapshot is sometimes refused where it used to work.
- Snapshots from before receipts say less. Where they cannot tell an edit from KaikiDE's output, the file is kept.
- The state directory grows by a copy of every file a pack replaced.
