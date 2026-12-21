package dbus

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	godbus "github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
)

// The server side of the freedesktop notification specification (ADR-0010).
const (
	notifyIface       = "org.freedesktop.Notifications"
	inlineReplyID     = "inline-reply"
	maxImageSide      = 4096
	notifySpecVersion = "1.2"
)

// Errors of the notification server.
var (
	ErrNameTaken = errors.New("another notification daemon owns org.freedesktop.Notifications")
	ErrBadImage  = errors.New("unusable image data")
)

// NotifyAction is one button a sender offers.
type NotifyAction struct {
	ID    string
	Label string
}

// NotifyRequest is a decoded Notify call.
type NotifyRequest struct {
	AppName          string
	ReplacesID       uint32
	AppIcon          string
	Summary          string
	Body             string
	Actions          []NotifyAction
	ExpireMS         int32
	Urgency          byte
	DesktopEntry     string
	ImagePath        string
	Transient        bool
	Resident         bool
	HasReply         bool
	ReplyPlaceholder string
}

// NotifyHandler receives what senders ask for; kaikid's notification service
// implements it.
type NotifyHandler interface {
	Notify(req NotifyRequest) uint32
	CloseNotification(id uint32)
}

// NotifyCapabilities is what GetCapabilities answers: the shell draws bodies
// with markup and links, buttons, keeps notifications after their popup
// (persistence) and takes inline replies (the KDE extension).
func NotifyCapabilities() []string {
	return []string{"body", "body-markup", "body-hyperlinks", "actions", "icon-static", "persistence", "inline-reply"}
}

// DecodeNotify turns Notify's arguments into a request. An odd action list
// loses its last element; the "inline-reply" action becomes HasReply rather
// than a button.
func DecodeNotify(appName string, replacesID uint32, appIcon, summary, body string, actions []string, hints map[string]godbus.Variant, expireMS int32) NotifyRequest {
	req := NotifyRequest{
		AppName: appName, ReplacesID: replacesID, AppIcon: appIcon,
		Summary: summary, Body: body, ExpireMS: expireMS, Urgency: 1,
	}
	for i := 0; i+1 < len(actions); i += 2 {
		if actions[i] == inlineReplyID {
			req.HasReply = true
			continue
		}
		req.Actions = append(req.Actions, NotifyAction{ID: actions[i], Label: actions[i+1]})
	}
	if v, ok := hints["urgency"].Value().(byte); ok {
		req.Urgency = v
	}
	req.DesktopEntry = hintString(hints, "desktop-entry")
	req.ImagePath = imagePath(firstHint(hints, "image-path", "image_path"))
	req.Transient = hintBool(hints, "transient")
	req.Resident = hintBool(hints, "resident")
	req.ReplyPlaceholder = hintString(hints, "x-kde-reply-placeholder-text")
	return req
}

func hintString(hints map[string]godbus.Variant, key string) string {
	s, _ := hints[key].Value().(string)
	return s
}

func hintBool(hints map[string]godbus.Variant, key string) bool {
	b, _ := hints[key].Value().(bool)
	return b
}

func firstHint(hints map[string]godbus.Variant, keys ...string) string {
	for _, k := range keys {
		if s := hintString(hints, k); s != "" {
			return s
		}
	}
	return ""
}

// imagePath turns a file URI into a path; anything else (a path or an icon
// name) is passed on as it is.
func imagePath(s string) string {
	if !strings.HasPrefix(s, "file://") {
		return s
	}
	u, err := url.Parse(s)
	if err != nil {
		return strings.TrimPrefix(s, "file://")
	}
	return u.Path
}

// WriteImageData writes a sender's raw image hint (image-data, or the older
// image_data and icon_data) as a PNG in dir and returns its path, or "" when
// there is none. Files are named by their content, so the same picture sent
// again is written once.
func WriteImageData(dir string, hints map[string]godbus.Variant) (string, error) {
	raw := rawImageHint(hints)
	if raw == nil {
		return "", nil
	}
	img, err := decodeImageData(raw)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	_ = binary.Write(sum, binary.LittleEndian, [2]int32{int32(img.Rect.Dx()), int32(img.Rect.Dy())}) //nolint:gosec // G115: sides are capped at maxImageSide.
	sum.Write(img.Pix)
	path := filepath.Join(dir, hex.EncodeToString(sum.Sum(nil))[:24]+".png")
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	return path, writePNG(dir, path, img)
}

func rawImageHint(hints map[string]godbus.Variant) []any {
	for _, k := range []string{"image-data", "image_data", "icon_data"} {
		if v, ok := hints[k].Value().([]any); ok {
			return v
		}
	}
	return nil
}

// writePNG writes through a temporary file, so the shell never reads half
// an image.
func writePNG(dir, path string, img image.Image) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".img-*")
	if err != nil {
		return err
	}
	err = png.Encode(tmp, img)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// rawImage is image-data's (iiibiiay): width, height, rowstride, has alpha,
// bits per sample, channels, pixels.
type rawImage struct {
	w, h, stride, bits, channels int32
	alpha                        bool
	pix                          []byte
}

func parseRawImage(raw []any) (rawImage, error) {
	var r rawImage
	if len(raw) != 7 {
		return r, fmt.Errorf("%w: %d fields, want 7", ErrBadImage, len(raw))
	}
	ints := [5]*int32{&r.w, &r.h, &r.stride, &r.bits, &r.channels}
	for i, idx := range []int{0, 1, 2, 4, 5} {
		v, ok := raw[idx].(int32)
		if !ok {
			return r, fmt.Errorf("%w: field %d is %T", ErrBadImage, idx, raw[idx])
		}
		*ints[i] = v
	}
	alpha, okA := raw[3].(bool)
	pix, okP := raw[6].([]byte)
	if !okA || !okP {
		return r, fmt.Errorf("%w: wrong field types", ErrBadImage)
	}
	r.alpha, r.pix = alpha, pix
	return r, nil
}

// validate checks the sizes before anything is allocated. Only 8-bit RGB
// and RGBA exist in practice.
func (r rawImage) validate() error {
	if r.w <= 0 || r.h <= 0 || r.w > maxImageSide || r.h > maxImageSide || r.bits != 8 {
		return fmt.Errorf("%w: %dx%d at %d bits", ErrBadImage, r.w, r.h, r.bits)
	}
	want := int32(3)
	if r.alpha {
		want = 4
	}
	if r.channels != want || r.stride < r.w*r.channels {
		return fmt.Errorf("%w: %d channels, rowstride %d", ErrBadImage, r.channels, r.stride)
	}
	if int64(len(r.pix)) < int64(r.stride)*int64(r.h-1)+int64(r.w*r.channels) {
		return fmt.Errorf("%w: %d bytes for %dx%d", ErrBadImage, len(r.pix), r.w, r.h)
	}
	return nil
}

func decodeImageData(raw []any) (*image.NRGBA, error) {
	r, err := parseRawImage(raw)
	if err != nil {
		return nil, err
	}
	if err := r.validate(); err != nil {
		return nil, err
	}
	w, h, stride, ch := int(r.w), int(r.h), int(r.stride), int(r.channels)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src := r.pix[y*stride+x*ch:]
			o := y*img.Stride + x*4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = src[0], src[1], src[2], 255
			if r.alpha {
				img.Pix[o+3] = src[3]
			}
		}
	}
	return img, nil
}

// NotifyServer owns org.freedesktop.Notifications on its own session
// connection, separate from the client's, so kaikid can still call the
// daemon (itself) as a client without deadlocking.
type NotifyServer struct {
	conn     *godbus.Conn
	handler  NotifyHandler
	imageDir string
	version  string
}

// ConnectNotifyServer opens a private session connection for the server.
func ConnectNotifyServer(handler NotifyHandler, imageDir, version string) (*NotifyServer, error) {
	conn, err := godbus.SessionBusPrivate()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if err := conn.Auth(nil); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if err := conn.Hello(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	return &NotifyServer{conn: conn, handler: handler, imageDir: imageDir, version: version}, nil
}

// Start exports the interface and takes the bus name. It fails with
// ErrNameTaken rather than queueing behind another daemon.
func (s *NotifyServer) Start() error {
	obj := notifyObject{s: s}
	if err := s.conn.Export(obj, notifyPath, notifyIface); err != nil {
		return err
	}
	node := &introspect.Node{
		Name: notifyPath,
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			{Name: notifyIface, Methods: introspect.Methods(obj), Signals: notifySignals()},
		},
	}
	if err := s.conn.Export(introspect.NewIntrospectable(node), notifyPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}
	reply, err := s.conn.RequestName(notifyDest, godbus.NameFlagDoNotQueue)
	if err != nil {
		return err
	}
	if reply != godbus.RequestNameReplyPrimaryOwner {
		return ErrNameTaken
	}
	return nil
}

func notifySignals() []introspect.Signal {
	arg := func(name, typ string) introspect.Arg { return introspect.Arg{Name: name, Type: typ} }
	return []introspect.Signal{
		{Name: "NotificationClosed", Args: []introspect.Arg{arg("id", "u"), arg("reason", "u")}},
		{Name: "ActionInvoked", Args: []introspect.Arg{arg("id", "u"), arg("action_key", "s")}},
		{Name: "NotificationReplied", Args: []introspect.Arg{arg("id", "u"), arg("text", "s")}},
	}
}

// Close releases the name and the connection.
func (s *NotifyServer) Close() error {
	return s.conn.Close()
}

// Closed emits NotificationClosed.
func (s *NotifyServer) Closed(id, reason uint32) {
	_ = s.conn.Emit(notifyPath, notifyIface+".NotificationClosed", id, reason)
}

// ActionInvoked emits ActionInvoked.
func (s *NotifyServer) ActionInvoked(id uint32, action string) {
	_ = s.conn.Emit(notifyPath, notifyIface+".ActionInvoked", id, action)
}

// Replied emits NotificationReplied.
func (s *NotifyServer) Replied(id uint32, text string) {
	_ = s.conn.Emit(notifyPath, notifyIface+".NotificationReplied", id, text)
}

// notifyObject is what the bus sees: godbus exports every method whose last
// result is *godbus.Error, so it holds only the specification's methods.
type notifyObject struct {
	s *NotifyServer
}

func (o notifyObject) Notify(appName string, replacesID uint32, appIcon, summary, body string, actions []string, hints map[string]godbus.Variant, expireMS int32) (uint32, *godbus.Error) {
	req := DecodeNotify(appName, replacesID, appIcon, summary, body, actions, hints, expireMS)
	if req.ImagePath == "" {
		// A broken image must not lose the notification.
		if p, err := WriteImageData(o.s.imageDir, hints); err == nil {
			req.ImagePath = p
		}
	}
	return o.s.handler.Notify(req), nil
}

func (o notifyObject) CloseNotification(id uint32) *godbus.Error {
	o.s.handler.CloseNotification(id)
	return nil
}

func (o notifyObject) GetCapabilities() ([]string, *godbus.Error) {
	return NotifyCapabilities(), nil
}

func (o notifyObject) GetServerInformation() (string, string, string, string, *godbus.Error) {
	return "KaikiDE", "KaikiDE", o.s.version, notifySpecVersion, nil
}
