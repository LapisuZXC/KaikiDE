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
	// SuppressSound is the suppress-sound hint: the sender plays its own
	// sound, or wants none.
	SuppressSound bool
	// Sound is the sender's own sound: an absolute path from the sound-file
	// hint, else the theme name of the sound-name hint.
	Sound string
}

// NotifyHandler receives what senders ask for; kaikid's notification service
// implements it.
type NotifyHandler interface {
	Notify(req NotifyRequest) uint32
	// CloseNotification reports whether the notification existed.
	CloseNotification(id uint32) bool
}

// NotifyCapabilities is what GetCapabilities answers: the shell draws bodies
// with markup and links, buttons, keeps notifications after their popup
// (persistence) and takes inline replies (the KDE extension). "sound" promises
// to play the sound-file hint and to obey suppress-sound. Without it Telegram
// plays its sound itself, past the user's rules and Do Not Disturb.
func NotifyCapabilities() []string {
	return []string{"body", "body-markup", "body-hyperlinks", "actions", "icon-static", "persistence", "inline-reply", "sound"}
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
	if v, ok := hintUrgency(hints); ok {
		req.Urgency = v
	}
	req.DesktopEntry = hintString(hints, "desktop-entry")
	req.ImagePath = imagePath(firstHint(hints, "image-path", "image_path"))
	req.Transient = hintBool(hints, "transient")
	req.Resident = hintBool(hints, "resident")
	req.ReplyPlaceholder = hintString(hints, "x-kde-reply-placeholder-text")
	req.SuppressSound = hintBool(hints, "suppress-sound")
	req.Sound = hintString(hints, "sound-name")
	if file := hintString(hints, "sound-file"); filepath.IsAbs(file) {
		req.Sound = filepath.Clean(file)
	}
	return req
}

// hintUrgency reads the urgency hint, which the specification types as a
// byte but senders also pass as other integers.
func hintUrgency(hints map[string]godbus.Variant) (byte, bool) {
	var n int64
	switch v := hints["urgency"].Value().(type) {
	case byte:
		n = int64(v)
	case int16:
		n = int64(v)
	case uint16:
		n = int64(v)
	case int32:
		n = int64(v)
	case uint32:
		n = int64(v)
	case int64:
		n = v
	case uint64:
		n = int64(min(v, 255))
	default:
		return 0, false
	}
	return byte(max(0, min(n, 2))), true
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

// imagePath accepts a file URI (as a path), an absolute path or an icon
// name. Other URLs are dropped: the shell must not fetch what a sender points
// it at.
func imagePath(s string) string {
	switch {
	case strings.HasPrefix(s, "file://"):
		u, err := url.Parse(s)
		if err != nil || !filepath.IsAbs(u.Path) {
			return ""
		}
		return u.Path
	case filepath.IsAbs(s):
		return s
	case s == "" || strings.ContainsAny(s, "/:"):
		return ""
	default:
		return s
	}
}

// NotifyImage picks the picture in the specification's order: image-data
// (written as a PNG in dir), image-path, then nothing when there is an app
// icon, and the old icon_data only without one. A broken image must not lose
// the notification, so a decoding error is no image.
func NotifyImage(dir string, req NotifyRequest, hints map[string]godbus.Variant) string {
	if p, err := writeImageHint(dir, hints, "image-data", "image_data"); err == nil && p != "" {
		return p
	}
	if req.ImagePath != "" || req.AppIcon != "" {
		return req.ImagePath
	}
	p, _ := writeImageHint(dir, hints, "icon_data")
	return p
}

// WriteImageData writes a sender's raw image hint (image-data, or the older
// image_data and icon_data) as a PNG in dir and returns its path, or "" when
// there is none. Files are named by their content, so the same picture sent
// again is written once.
func WriteImageData(dir string, hints map[string]godbus.Variant) (string, error) {
	return writeImageHint(dir, hints, "image-data", "image_data", "icon_data")
}

func writeImageHint(dir string, hints map[string]godbus.Variant, keys ...string) (string, error) {
	if dir == "" {
		return "", nil
	}
	raw := rawImageHint(hints, keys...)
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

func rawImageHint(hints map[string]godbus.Variant, keys ...string) []any {
	for _, k := range keys {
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
	// A connection of its own (ConnectSessionBus is private, unlike
	// SessionBus), separate from the client's.
	conn, err := godbus.ConnectSessionBus()
	if err != nil {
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

// Done is closed when the bus connection goes, and with it the name: kaikid
// then tries to take the name again.
func (s *NotifyServer) Done() <-chan struct{} {
	return s.conn.Context().Done()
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
	req.ImagePath = NotifyImage(o.s.imageDir, req, hints)
	return o.s.handler.Notify(req), nil
}

// CloseNotification answers an id that does not exist with an empty error,
// as the specification asks.
func (o notifyObject) CloseNotification(id uint32) *godbus.Error {
	if !o.s.handler.CloseNotification(id) {
		return godbus.NewError(notifyIface+".Error.NotFound", nil)
	}
	return nil
}

func (o notifyObject) GetCapabilities() ([]string, *godbus.Error) {
	return NotifyCapabilities(), nil
}

func (o notifyObject) GetServerInformation() (string, string, string, string, *godbus.Error) {
	return "KaikiDE", "KaikiDE", o.s.version, notifySpecVersion, nil
}
