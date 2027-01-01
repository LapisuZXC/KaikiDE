# ADR-0016: A first-party launcher beside rofi

- **Status:** Accepted
- **Date:** 2027-01-01
- **Amends:** [ADR-0008](0008-de-inspired-by-hyde.md), which left the launcher to stock tools

## Context

ADR-0008 rejects a first-party launcher, because it would compete with tools that already work. rofi does work, and nothing here is about replacing it.

What rofi cannot do is belong to `gaze`, the window animation in which a window opens as an eye. A launcher whose applications are eyes, where the chosen one turns into the opening window, is a part of that animation rather than a better list. No launcher for Wayland (rofi, fuzzel, walker, anyrun) places items freely, animates them or hands them over to the compositor.

## Decision

**KaikiDE has two launchers: a theme names one, and the user can choose the other for it.** rofi stays the one of a theme that names none, a required package and the fallback.

1. **One command.** `kaiki ui launcher` opens the chosen launcher. The bar button and `SUPER + A` run it, so a change of launcher touches no keybind. Without the shell or kaikid it opens rofi, so that a desktop is not left without a launcher.
2. **The launcher is a part of the look:** `ui.launcher` in a theme, and the user's own choice per theme in `ui.json`, as for the corner radius. The eyes belong to a theme with a mood for them (Yomi) and would be strange in a plain one. The first design kept one setting for the whole desktop, so that muscle memory survives a theme switch; the key and the typing are the same in both launchers, and that is enough.
3. **Go reads and starts applications, QML draws them.** `internal/launcher` reads the desktop entries, orders them and starts one by its id. The shell never sends a command line, and a program started from it lives outside the shell's cgroup, so restarting the shell closes nothing.
4. **The place of an application does not move by itself.** No sorting by use: an eye is found by where it is. The user orders them in `launcher.json`.
5. **The look is that of `gaze`, at rest.** The same cells, ink and paper, in every theme, as `gaze` itself has them. The grain does not boil: an animation lasts a second, a launcher is read for many, and the moving grain tired the eyes. The veil, the labels and the search box follow the theme.
6. **Marks are drawn by hand**, 11×11 cells. Icons scaled down to that size by a program were tried on installed applications, and most became blots. An application without a mark of its own gets that of its category.
7. **It is a window, not a layer.** hyprimate animates windows, so the launcher opens and closes in the style of the theme without an effect made for it, and every new style comes for free. The price is a second window for the blur, rules in `animations.lua`, and a handler that undoes the keys made for windows.

## Rejected alternatives

- **Replace rofi.** The clipboard, Wi-Fi and power menus use it, and a list is the better launcher for many people.
- **Draw with `Canvas`.** In the worst case it took 95 % of a processor core; the shader takes about 30 %.
- **A layer surface, as the other panels are.** It was built too: the plugin then has to learn to animate layers, a far larger patch to carry from one release of hyprimate to the next, and both looked the same.
- **Start programs from QML.** They would be children of `kaiki-shell.service` and die with it.

## Consequences

- A surface to maintain: a shader, a layout and a set of marks.
- A patch of hyprimate to carry. Without it the launcher still works, with Hyprland's own animation.
- A new shell surface must keep the promise of ADR-0008: nothing runs while nothing moves.
- Everything else ADR-0008 says about stock tools stands. This is not a step towards a first-party bar.
