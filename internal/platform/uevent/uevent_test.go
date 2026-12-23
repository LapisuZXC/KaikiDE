package uevent_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/uevent"
)

// kernelMessage builds a uevent datagram the way the kernel lays it out:
// "<action>@<devpath>", then NUL-terminated KEY=value pairs. The fields are
// those of `udevadm monitor --kernel --property` for a USB flash drive.
func kernelMessage(fields ...string) []byte {
	return []byte(strings.Join(fields, "\x00") + "\x00")
}

func flashDriveAdd() []byte {
	return kernelMessage(
		"add@/devices/pci0000:00/0000:00:08.1/0000:04:00.4/usb3/3-3",
		"ACTION=add",
		"DEVPATH=/devices/pci0000:00/0000:00:08.1/0000:04:00.4/usb3/3-3",
		"SUBSYSTEM=usb",
		"MAJOR=189",
		"MINOR=261",
		"DEVNAME=bus/usb/003/006",
		"DEVTYPE=usb_device",
		"PRODUCT=781/5581/100",
		"TYPE=0/0/0",
		"BUSNUM=003",
		"DEVNUM=006",
		"SEQNUM=5121",
	)
}

func flashDriveRemove() []byte {
	return kernelMessage(
		"remove@/devices/pci0000:00/0000:00:08.1/0000:04:00.4/usb3/3-3",
		"ACTION=remove",
		"DEVPATH=/devices/pci0000:00/0000:00:08.1/0000:04:00.4/usb3/3-3",
		"SUBSYSTEM=usb",
		"MAJOR=189",
		"MINOR=261",
		"DEVNAME=bus/usb/003/006",
		"DEVTYPE=usb_device",
		"PRODUCT=781/5581/100",
		"TYPE=0/0/0",
		"BUSNUM=003",
		"DEVNUM=006",
		"SEQNUM=5140",
	)
}

func TestParseReadsAKernelMessage(t *testing.T) {
	t.Parallel()

	got, ok := uevent.Parse(flashDriveAdd())
	want := uevent.Event{
		Action:    "add",
		DevPath:   "/devices/pci0000:00/0000:00:08.1/0000:04:00.4/usb3/3-3",
		Subsystem: "usb",
		DevType:   "usb_device",
	}
	if !ok || got != want {
		t.Fatalf("Parse = %+v, %v; want %+v", got, ok, want)
	}
}

func TestParseRejectsWhatIsNotAKernelMessage(t *testing.T) {
	t.Parallel()

	cases := map[string][]byte{
		"empty":   nil,
		"garbage": []byte("hello"),
		// udev's own broadcasts (netlink group 2) start with this magic.
		"libudev":     append([]byte("libudev\x00\xfe\xed\xca\xfe"), flashDriveAdd()...),
		"no action":   kernelMessage("add@/devices/x", "DEVPATH=/devices/x", "SUBSYSTEM=usb"),
		"no devpath":  kernelMessage("add@/devices/x", "ACTION=add", "SUBSYSTEM=usb"),
		"header only": []byte("add@/devices/x"),
	}
	for name, msg := range cases {
		if ev, ok := uevent.Parse(msg); ok {
			t.Errorf("%s: Parse accepted %+v", name, ev)
		}
	}
}

func TestParseKeepsAValueWithAnEqualsSign(t *testing.T) {
	t.Parallel()

	msg := kernelMessage("change@/devices/x", "ACTION=change", "DEVPATH=/devices/a=b", "SUBSYSTEM=block")
	got, ok := uevent.Parse(msg)
	if !ok || got.DevPath != "/devices/a=b" || got.Subsystem != "block" || got.DevType != "" {
		t.Fatalf("Parse = %+v, %v", got, ok)
	}
}

// fakeConn hands out datagrams in order, then blocks until it is closed, as
// a socket does.
type fakeConn struct {
	queue  []datagram
	closed chan struct{}
	once   sync.Once
}

type datagram struct {
	msg        []byte
	fromKernel bool
	err        error
}

func newFakeConn(queue ...datagram) *fakeConn {
	return &fakeConn{queue: queue, closed: make(chan struct{})}
}

func (f *fakeConn) Receive() ([]byte, bool, error) {
	if len(f.queue) == 0 {
		<-f.closed
		return nil, false, os.ErrClosed
	}
	d := f.queue[0]
	f.queue = f.queue[1:]
	return d.msg, d.fromKernel, d.err
}

func (f *fakeConn) Close() error {
	f.once.Do(func() { close(f.closed) })
	return nil
}

func TestListenDeliversOnlyKernelMessages(t *testing.T) {
	t.Parallel()

	conn := newFakeConn(
		// Another local process can send to the socket; only the kernel
		// (sender port 0) is believed.
		datagram{msg: flashDriveAdd(), fromKernel: false},
		datagram{msg: []byte("noise"), fromKernel: true},
		// The kernel reports a full receive buffer this way; the next
		// read works again.
		datagram{err: syscall.ENOBUFS},
		datagram{msg: flashDriveRemove(), fromKernel: true},
	)
	ctx, cancel := context.WithCancel(context.Background())
	var got []uevent.Event
	err := uevent.Listen(ctx, conn, func(e uevent.Event) {
		got = append(got, e)
		cancel()
	})
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	if len(got) != 1 || got[0].Action != "remove" {
		t.Fatalf("events = %+v, want the one kernel remove", got)
	}
}

var errBroken = errors.New("socket broke")

func TestListenReturnsAReadError(t *testing.T) {
	t.Parallel()

	conn := newFakeConn(datagram{err: errBroken})
	err := uevent.Listen(context.Background(), conn, func(uevent.Event) {})
	if !errors.Is(err, errBroken) {
		t.Fatalf("Listen = %v, want the read error", err)
	}
}

// sysfsTree builds /sys/bus/usb/devices with the links and `removable`
// files of a laptop: a root hub, a built-in Bluetooth adapter and a mouse.
func sysfsTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	hub := "devices/pci0000:00/0000:04:00.4/usb3"
	devices := map[string]string{
		hub:          "unknown",
		hub + "/3-3": "removable",
		hub + "/3-4": "fixed",
	}
	bus := filepath.Join(root, "bus/usb/devices")
	if err := os.MkdirAll(bus, 0o700); err != nil {
		t.Fatal(err)
	}
	for dir, removable := range devices {
		full := filepath.Join(root, dir)
		if err := os.MkdirAll(full, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(full, "removable"), []byte(removable+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join("../../..", dir), filepath.Join(bus, filepath.Base(dir))); err != nil {
			t.Fatal(err)
		}
	}
	// Interfaces are listed beside devices and are not devices.
	iface := filepath.Join(root, hub, "3-3/3-3:1.0")
	if err := os.MkdirAll(iface, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("../../..", hub, "3-3/3-3:1.0"), filepath.Join(bus, "3-3:1.0")); err != nil {
		t.Fatal(err)
	}
	return root
}

func usbEvent(action, devPath string) uevent.Event {
	return uevent.Event{Action: action, DevPath: devPath, Subsystem: "usb", DevType: "usb_device"}
}

func plug(t *testing.T, root, devPath, removable string) {
	t.Helper()
	dir := filepath.Join(root, devPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if removable == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "removable"), []byte(removable+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUSBDevicesReportsPluggableDevicesOnly(t *testing.T) {
	t.Parallel()

	const bus = "/devices/pci0000:00/0000:04:00.4/usb3"
	root := sysfsTree(t)
	usb := uevent.NewUSBDevices(root)
	plug(t, root, bus+"/3-1", "removable")
	plug(t, root, bus+"/3-2", "unknown")
	plug(t, root, bus+"/3-5", "fixed")
	plug(t, root, bus+"/3-6", "") // gone before its attribute could be read
	plug(t, root, "/devices/pci0000:00/0000:04:00.4/usb5", "unknown")

	cases := []struct {
		name string
		ev   uevent.Event
		want uevent.USBChange
	}{
		{"a flash drive is plugged in", usbEvent("add", bus+"/3-1"), uevent.USBAdded},
		{"a device of unknown removability counts", usbEvent("add", bus+"/3-2"), uevent.USBAdded},
		{"a built-in device re-appears", usbEvent("add", bus+"/3-5"), uevent.USBNone},
		{"a device with no attribute counts", usbEvent("add", bus+"/3-6"), uevent.USBAdded},
		{"a root hub appears", usbEvent("add", "/devices/pci0000:00/0000:04:00.4/usb5"), uevent.USBNone},
		{"an interface is not a device", uevent.Event{Action: "add", DevPath: bus + "/3-1/3-1:1.0", Subsystem: "usb", DevType: "usb_interface"}, uevent.USBNone},
		{"another subsystem", uevent.Event{Action: "add", DevPath: bus + "/3-1/host0", Subsystem: "scsi", DevType: "scsi_host"}, uevent.USBNone},
		{"a driver binds", usbEvent("bind", bus+"/3-1"), uevent.USBNone},
		{"the flash drive is pulled", usbEvent("remove", bus+"/3-1"), uevent.USBRemoved},
		{"it cannot be pulled twice", usbEvent("remove", bus+"/3-1"), uevent.USBNone},
		{"the built-in device goes", usbEvent("remove", bus+"/3-5"), uevent.USBNone},
		{"a root hub goes", usbEvent("remove", "/devices/pci0000:00/0000:04:00.4/usb5"), uevent.USBNone},
		{"a device never seen goes", usbEvent("remove", bus+"/3-9"), uevent.USBNone},
	}
	for _, tc := range cases {
		if got := usb.Change(tc.ev); got != tc.want {
			t.Errorf("%s: Change = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestUSBDevicesKnowsWhatWasPluggedInBeforeItStarted(t *testing.T) {
	t.Parallel()

	const bus = "/devices/pci0000:00/0000:04:00.4/usb3"
	usb := uevent.NewUSBDevices(sysfsTree(t))

	if got := usb.Change(usbEvent("remove", bus+"/3-3")); got != uevent.USBRemoved {
		t.Errorf("the mouse plugged in before the start: Change = %v, want removed", got)
	}
	if got := usb.Change(usbEvent("remove", bus+"/3-4")); got != uevent.USBNone {
		t.Errorf("the built-in adapter: Change = %v, want none", got)
	}
	if got := usb.Change(usbEvent("remove", bus)); got != uevent.USBNone {
		t.Errorf("the root hub: Change = %v, want none", got)
	}
}

func TestUSBDevicesWorksWithoutSysfs(t *testing.T) {
	t.Parallel()

	usb := uevent.NewUSBDevices(filepath.Join(t.TempDir(), "absent"))
	if got := usb.Change(usbEvent("add", "/devices/usb1/1-1")); got != uevent.USBAdded {
		t.Fatalf("Change = %v, want added", got)
	}
}
