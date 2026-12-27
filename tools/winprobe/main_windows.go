// Command winprobe, built for Windows, is the fullscreen program under test: see main.go.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"github.com/LapisuZXC/KaikiDE/tools/winprobe/pattern"
)

var (
	user32 = syscall.NewLazyDLL("user32.dll")
	gdi32  = syscall.NewLazyDLL("gdi32.dll")

	getSystemMetrics      = user32.NewProc("GetSystemMetrics")
	changeDisplaySettings = user32.NewProc("ChangeDisplaySettingsW")
	registerClass         = user32.NewProc("RegisterClassExW")
	createWindow          = user32.NewProc("CreateWindowExW")
	defWindowProc         = user32.NewProc("DefWindowProcW")
	peekMessage           = user32.NewProc("PeekMessageW")
	dispatchMessage       = user32.NewProc("DispatchMessageW")
	setWindowPos          = user32.NewProc("SetWindowPos")
	setForegroundWindow   = user32.NewProc("SetForegroundWindow")
	getClientRect         = user32.NewProc("GetClientRect")
	loadCursor            = user32.NewProc("LoadCursorW")
	getCursorPos          = user32.NewProc("GetCursorPos")
	screenToClient        = user32.NewProc("ScreenToClient")
	setProcessDPIAware    = user32.NewProc("SetProcessDPIAware")
	getDC                 = user32.NewProc("GetDC")
	releaseDC             = user32.NewProc("ReleaseDC")
	getDeviceCaps         = gdi32.NewProc("GetDeviceCaps")
	setDIBitsToDevice     = gdi32.NewProc("SetDIBitsToDevice")
)

const (
	wsPopupVisible  = 0x90000000
	wmDestroy       = 0x2
	wmKeyDown       = 0x100
	idcArrow        = 32512
	vkEscape        = 0x1B
	pmRemove        = 1
	swpNoZOrder     = 0x4
	swpFrameChanged = 0x20
	cdsFullscreen   = 4
	dmPelsWidth     = 0x80000
	dmPelsHeight    = 0x100000
	logPixelsX      = 88
)

type rect struct{ left, top, right, bottom int32 }

type message struct {
	hwnd           uintptr
	id             uint32
	wparam, lparam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

type windowClass struct {
	size, style            uint32
	proc                   uintptr
	classExtra, wndExtra   int32
	instance, icon, cursor uintptr
	background             uintptr
	menu, name             *uint16
	smallIcon              uintptr
}

// devMode is DEVMODEW with the fields a mode change does not use left opaque.
type devMode struct {
	_             [68]byte
	size, extra   uint16
	fields        uint32
	_             [92]byte
	bits          uint32
	width, height uint32
	_             [40]byte
}

type bitmapInfo struct {
	size                   uint32
	width, height          int32
	planes, bits           uint16
	compression, imageSize uint32
	xPerMeter, yPerMeter   int32
	used, important        uint32
}

type size struct{ W, H int }

// report is what the program itself saw; the screenshot shows what the user saw.
type report struct {
	Arch                   string
	DPI                    int
	Before, During, After  size
	Client                 size
	ModeChange             int32
	Frames                 int
	LongestFrameMillis     int64
	PointerFirst, PointerL image.Point
}

func screen() size {
	w, _, _ := getSystemMetrics.Call(0)
	h, _, _ := getSystemMetrics.Call(1)
	return size{int(w), int(h)}
}

func main() {
	width := flag.Int("width", 0, "change the display mode to this width (0: keep the mode, borderless window)")
	height := flag.Int("height", 0, "change the display mode to this height")
	seconds := flag.Int("seconds", 10, "quit after this many seconds; Escape quits sooner")
	late := flag.Bool("late", false, "open a small window and make it fullscreen a second later, as many games do")
	out := flag.String("report", "", "write what the program saw to this JSON file")
	hide := flag.Bool("hide-cursor", false, "hide the system cursor, as a game that turns the view with the mouse does: Wine then locks the pointer")
	flag.Parse()

	// A window and its messages belong to one thread.
	runtime.LockOSThread()
	r := run(size{*width, *height}, time.Duration(*seconds)*time.Second, *late, *hide)
	data, err := json.MarshalIndent(r, "", "  ")
	if err == nil && *out != "" {
		err = os.WriteFile(*out, append(data, '\n'), 0o600)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "winprobe:", err)
		os.Exit(1)
	}
	fmt.Println(string(data))
}

func run(mode size, limit time.Duration, late, hideCursor bool) report {
	_, _, _ = setProcessDPIAware.Call()
	r := report{Arch: runtime.GOARCH, Before: screen()}
	if mode.W > 0 && mode.H > 0 {
		dm := devMode{fields: dmPelsWidth | dmPelsHeight, width: uint32(mode.W), height: uint32(mode.H)}
		dm.size = uint16(unsafe.Sizeof(dm))
		res, _, _ := changeDisplaySettings.Call(uintptr(unsafe.Pointer(&dm)), cdsFullscreen)
		r.ModeChange = int32(res)
	}
	r.During = screen()
	first := r.During
	if late {
		first = size{r.During.W / 2, r.During.H / 2}
	}
	hwnd, quit := open(first, hideCursor)
	show(hwnd, quit, limit, late, &r)
	if mode.W > 0 {
		_, _, _ = changeDisplaySettings.Call(0, 0)
	}
	r.After = screen()
	return r
}

func open(s size, hideCursor bool) (hwnd uintptr, quit *bool) {
	quit = new(bool)
	name, _ := syscall.UTF16PtrFromString("winprobe")
	wc := windowClass{name: name, proc: syscall.NewCallback(func(h, msg, w, l uintptr) uintptr {
		if msg == wmDestroy || msg == wmKeyDown && w == vkEscape {
			*quit = true
			return 0
		}
		res, _, _ := defWindowProc.Call(h, msg, w, l)
		return res
	})}
	wc.size = uint32(unsafe.Sizeof(wc))
	if !hideCursor {
		wc.cursor, _, _ = loadCursor.Call(0, idcArrow)
	}
	_, _, _ = registerClass.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ = createWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)),
		wsPopupVisible, 0, 0, uintptr(s.W), uintptr(s.H), 0, 0, 0, 0)
	_, _, _ = setForegroundWindow.Call(hwnd)
	return hwnd, quit
}

func show(hwnd uintptr, quit *bool, limit time.Duration, late bool, r *report) {
	dc, _, _ := getDC.Call(hwnd)
	defer func() { _, _, _ = releaseDC.Call(hwnd, dc) }()
	dpi, _, _ := getDeviceCaps.Call(dc, logPixelsX)
	r.DPI = int(dpi)
	start := time.Now()
	last := start
	for !*quit && time.Since(start) < limit {
		var m message
		for {
			got, _, _ := peekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if got == 0 {
				break
			}
			_, _, _ = dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
		if late && time.Since(start) > time.Second {
			late = false
			_, _, _ = setWindowPos.Call(hwnd, 0, 0, 0, uintptr(r.During.W), uintptr(r.During.H), swpNoZOrder|swpFrameChanged)
		}
		var c rect
		_, _, _ = getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&c)))
		r.Client = size{int(c.right), int(c.bottom)}
		p := pointer(hwnd)
		if r.Frames == 0 {
			r.PointerFirst = p
		}
		r.PointerL = p
		if r.Client.W > 0 && r.Client.H > 0 {
			paint(dc, r.Client, p, r.Frames)
		}
		r.Frames++
		r.LongestFrameMillis = max(r.LongestFrameMillis, time.Since(last).Milliseconds())
		last = time.Now()
		time.Sleep(10 * time.Millisecond)
	}
}

func pointer(hwnd uintptr) image.Point {
	var p struct{ x, y int32 }
	_, _, _ = getCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	_, _, _ = screenToClient.Call(hwnd, uintptr(unsafe.Pointer(&p)))
	return image.Pt(int(p.x), int(p.y))
}

func paint(dc uintptr, s size, p image.Point, tick int) {
	img := image.NewRGBA(image.Rect(0, 0, s.W, s.H))
	pattern.Draw(img, p, tick)
	// GDI wants BGRA, and a negative height for rows from the top.
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
	}
	bi := bitmapInfo{width: int32(s.W), height: -int32(s.H), planes: 1, bits: 32}
	bi.size = uint32(unsafe.Sizeof(bi))
	_, _, _ = setDIBitsToDevice.Call(dc, 0, 0, uintptr(s.W), uintptr(s.H), 0, 0, 0, uintptr(s.H),
		uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
}
