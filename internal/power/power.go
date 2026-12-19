// Package power reads the laptop battery and keeps "caffeine mode": an idle
// inhibitor that stops hypridle from locking or blanking the screen. Waybar shows
// both as one module, a coffee cup.
package power

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// DefaultSupplyDir is where the kernel lists power supplies.
const DefaultSupplyDir = "/sys/class/power_supply"

// Battery is the system battery's state; Present is false on machines without one.
type Battery struct {
	Present  bool
	Capacity int
	// Status is the kernel's word: Charging, Discharging, Full, Not charging or Unknown.
	Status string
}

// ReadBattery returns the first system battery under dir. Peripheral batteries
// (a mouse, a headset) report scope "Device" and are skipped. A missing dir means
// no battery, not an error: desktops and containers have none.
func ReadBattery(dir string) (Battery, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return Battery{}, nil
	}
	if err != nil {
		return Battery{}, fmt.Errorf("power: read %s: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		d := filepath.Join(dir, name)
		if readField(d, "type") != "Battery" || readField(d, "scope") == "Device" {
			continue
		}
		capacity, err := strconv.Atoi(readField(d, "capacity"))
		if err != nil {
			continue
		}
		status := readField(d, "status")
		if status == "" {
			status = "Unknown"
		}
		return Battery{Present: true, Capacity: capacity, Status: status}, nil
	}
	return Battery{}, nil
}

func readField(dir, name string) string {
	b, err := readUnder(dir, name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// readUnder reads name inside dir without following a path out of it.
func readUnder(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	return root.ReadFile(name)
}

// Battery levels at which the module turns to the warning and critical colors.
const (
	warningLevel  = 25
	criticalLevel = 12
)

// Nerd Font glyphs: the cup is full while caffeine mode is on.
const (
	cupFull  = "󰅶" // nf-md-coffee
	cupEmpty = "󰛊" // nf-md-coffee_outline
	bolt     = "󱐋" // nf-md-lightning_bolt
)

// Module is a Waybar custom module line (return-type json).
type Module struct {
	Text       string   `json:"text"`
	Tooltip    string   `json:"tooltip"`
	Class      []string `json:"class,omitempty"`
	Percentage int      `json:"percentage,omitempty"`
}

// WaybarModule renders the battery and caffeine mode as one coffee cup.
func WaybarModule(b Battery, caffeine bool) Module {
	icon, mode := cupEmpty, "off: click to keep the screen awake"
	var class []string
	if caffeine {
		icon, mode = cupFull, "on: no idle lock or screen blanking (click to turn off)"
		class = append(class, "caffeine")
	}
	if !b.Present {
		return Module{
			Text:    icon,
			Tooltip: "Caffeine " + mode,
			Class:   append(class, "no-battery"),
		}
	}
	text := icon
	switch {
	case b.Status == "Charging":
		text += bolt
		class = append(class, "charging")
	case b.Status == "Full":
		class = append(class, "full")
	case b.Capacity <= criticalLevel:
		class = append(class, "critical")
	case b.Capacity <= warningLevel:
		class = append(class, "warning")
	}
	return Module{
		Text:       fmt.Sprintf("%s %d%%", text, b.Capacity),
		Tooltip:    fmt.Sprintf("Battery %d%% · %s\nCaffeine %s", b.Capacity, strings.ToLower(b.Status), mode),
		Class:      class,
		Percentage: b.Capacity,
	}
}
