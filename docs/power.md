# Battery and caffeine mode (`internal/power`)

Waybar shows the battery and caffeine mode as one module, a coffee cup:

- **The cup** is empty (`󰛊`) normally and full (`󰅶`) while caffeine mode is on; a bolt (`󱐋`) follows it while charging, then the charge in percent.
- **A click** toggles caffeine mode: no idle lock, no screen blanking, no idle suspend. The module gets the `caffeine` CSS class, and `charging`, `full`, `warning` (≤ 25%) or `critical` (≤ 12%) from the battery.
- **Without a battery** (a desktop) the cup alone stays, as the caffeine toggle.

```text
kaiki waybar battery          # one Waybar JSON line; the default config runs it every 30 s
kaiki caffeine <status|toggle|on|off>
```

## How it works

- `power.ReadBattery` reads the first system battery under `/sys/class/power_supply`; peripheral batteries (`scope` = `Device`, such as a mouse) are skipped.
- Caffeine mode is one holder process, `systemd-inhibit --what=idle --who=KaikiDE --mode=block sleep infinity`, started in its own session so it outlives the click. hypridle honors systemd idle inhibitors (`ignore_systemd_inhibit` is false by default). Unlike Waybar's `idle_inhibitor` module it needs no visible surface, so the battery module can toggle it. It shows in `systemd-inhibit --list` as `KaikiDE`.
- The holder's pid is in `$XDG_RUNTIME_DIR/kaiki-caffeine.pid`, so caffeine mode ends with the session. A pid counts only while `/proc/<pid>/cmdline` is that `systemd-inhibit` with `--who=KaikiDE`: a pid the kernel has reused for another process is never reported or killed. Stopping signals the holder's process group, so its `sleep` child goes too.
- Waybar reruns a custom module's `exec` right after a click (`exec-on-event`), so `kaiki caffeine toggle` waits until the holder is visible before it returns. A toggle from anywhere else (a keybind, a terminal) sends every Waybar `SIGRTMIN+10`, the module's `"signal": 10`, so the cup updates at once.
