package uevent

import (
	"os"
	"path/filepath"
	"strings"
)

// USBChange says what an event means for the USB devices a person plugs in.
type USBChange int

// The changes Change reports.
const (
	USBNone USBChange = iota
	USBAdded
	USBRemoved
)

// USBDevices tells plugged and pulled USB devices from the rest of the
// kernel's events. It remembers the devices it counted, because a removed
// device's sysfs attributes are gone by the time its event arrives.
type USBDevices struct {
	sysfs   string
	present map[string]bool
}

// NewUSBDevices starts with the devices plugged in now, so pulling one of
// them is noticed. sysfs is the mount point, "/sys".
func NewUSBDevices(sysfs string) *USBDevices {
	u := &USBDevices{sysfs: sysfs, present: map[string]bool{}}
	bus := filepath.Join(sysfs, "bus/usb/devices")
	entries, _ := os.ReadDir(bus)
	for _, e := range entries {
		// Interfaces ("3-3:1.0") are listed beside the devices.
		if strings.Contains(e.Name(), ":") {
			continue
		}
		// Each entry links to the device: "../../../devices/pci.../usb3/3-3".
		link, err := os.Readlink(filepath.Join(bus, e.Name()))
		if err != nil {
			continue
		}
		devPath, ok := strings.CutPrefix(filepath.Join(bus, link), filepath.Clean(sysfs))
		if ok && u.pluggable(devPath) {
			u.present[devPath] = true
		}
	}
	return u
}

// Change classifies one event. Only whole devices count (an interface event
// would repeat per function of the device), and never a root hub or a
// device the firmware marks as built in: a laptop's Bluetooth adapter
// re-appears on every rfkill toggle.
func (u *USBDevices) Change(ev Event) USBChange {
	if ev.Subsystem != "usb" || ev.DevType != "usb_device" {
		return USBNone
	}
	switch ev.Action {
	case "add":
		if u.pluggable(ev.DevPath) {
			u.present[ev.DevPath] = true
			return USBAdded
		}
	case "remove":
		if u.present[ev.DevPath] {
			delete(u.present, ev.DevPath)
			return USBRemoved
		}
	}
	return USBNone
}

// pluggable reads the device's `removable` attribute. "unknown" and a
// missing attribute count as pluggable: most hubs do not say.
func (u *USBDevices) pluggable(devPath string) bool {
	if isRootHub(devPath) {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(u.sysfs, devPath, "removable")) //nolint:gosec // G304: a sysfs attribute of a device the kernel named
	return err != nil || strings.TrimSpace(string(raw)) != "fixed"
}

// isRootHub reports whether the path ends in "usb<N>", the host
// controller's own hub.
func isRootHub(devPath string) bool {
	n, ok := strings.CutPrefix(filepath.Base(devPath), "usb")
	if !ok || n == "" {
		return false
	}
	return strings.Trim(n, "0123456789") == ""
}
