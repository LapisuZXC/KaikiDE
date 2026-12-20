package dbus

import (
	"context"
	"fmt"
)

const (
	busDest         = "org.freedesktop.DBus"
	busPath         = "/org/freedesktop/DBus"
	busNameHasOwner = "org.freedesktop.DBus.NameHasOwner"

	fcitxDest       = "org.fcitx.Fcitx5"
	fcitxPath       = "/controller"
	fcitxIface      = "org.fcitx.Fcitx.Controller1."
	fcitxCurGroup   = fcitxIface + "CurrentInputMethodGroup"
	fcitxCurIM      = fcitxIface + "CurrentInputMethod"
	fcitxGroupInfo  = fcitxIface + "FullInputMethodGroupInfo"
	fcitxSetCurIM   = fcitxIface + "SetCurrentIM"
	fcitxEntryArity = 9
)

// FcitxInputMethod is one input method of an fcitx5 group, as the controller reports it.
type FcitxInputMethod struct {
	// Name is the unique name SetCurrentIM takes: "keyboard-us", "mozc".
	Name string
	// Title is the human name: "Keyboard - English (US)", "Mozc".
	Title string
	// Label is the short tray label: "en", "あ".
	Label string
	// Language is the language code: "en", "ja".
	Language string
	// Addon is the engine: "keyboard" for plain layouts.
	Addon string
	// Layout is the method's own keyboard layout; empty means the group default.
	Layout string
}

// FcitxGroup is the active fcitx5 input method group and its current method.
type FcitxGroup struct {
	Name          string
	Current       string
	DefaultLayout string
	Methods       []FcitxInputMethod
}

// FcitxGroup reads the current fcitx5 group. It returns ErrUnavailable when fcitx5
// is not running and never starts it.
func (c *Client) FcitxGroup(ctx context.Context) (FcitxGroup, error) {
	if err := c.requireFcitx(ctx); err != nil {
		return FcitxGroup{}, err
	}
	name, err := c.callString(ctx, fcitxCurGroup)
	if err != nil {
		return FcitxGroup{}, err
	}
	current, err := c.callString(ctx, fcitxCurIM)
	if err != nil {
		return FcitxGroup{}, err
	}
	body, err := c.conn.CallWithContext(ctx, fcitxDest, fcitxPath, fcitxGroupInfo, name)
	if err != nil {
		return FcitxGroup{}, fmt.Errorf("fcitx5 group info: %w", err)
	}
	g, err := decodeFcitxGroup(body)
	if err != nil {
		return FcitxGroup{}, err
	}
	g.Name = name
	g.Current = current
	return g, nil
}

// FcitxSetInputMethod switches fcitx5 to the named input method of its current group.
func (c *Client) FcitxSetInputMethod(ctx context.Context, name string) error {
	if err := c.requireFcitx(ctx); err != nil {
		return err
	}
	if _, err := c.conn.CallWithContext(ctx, fcitxDest, fcitxPath, fcitxSetCurIM, name); err != nil {
		return fmt.Errorf("fcitx5 set input method: %w", err)
	}
	return nil
}

// requireFcitx asks the bus whether fcitx5 runs. fcitx5 ships a D-Bus activation
// file, so a direct call would launch it for users who installed but do not use it.
func (c *Client) requireFcitx(ctx context.Context) error {
	if c == nil || c.conn == nil {
		return ErrUnavailable
	}
	body, err := c.conn.CallWithContext(ctx, busDest, busPath, busNameHasOwner, fcitxDest)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(body) == 0 {
		return fmt.Errorf("%w: empty NameHasOwner reply", ErrProtocol)
	}
	if owned, ok := body[0].(bool); !ok || !owned {
		return fmt.Errorf("%w: fcitx5 is not running", ErrUnavailable)
	}
	return nil
}

func (c *Client) callString(ctx context.Context, method string) (string, error) {
	body, err := c.conn.CallWithContext(ctx, fcitxDest, fcitxPath, method)
	if err != nil {
		return "", fmt.Errorf("fcitx5 %s: %w", method, err)
	}
	if len(body) == 0 {
		return "", fmt.Errorf("%w: empty %s reply", ErrProtocol, method)
	}
	s, ok := body[0].(string)
	if !ok {
		return "", fmt.Errorf("%w: %s reply type %T, want string", ErrProtocol, method, body[0])
	}
	return s, nil
}

// decodeFcitxGroup reads the (sssa{sv}a(sssssssbsa{sv})) reply: group name, default
// input method, default layout, properties and the entries.
func decodeFcitxGroup(body []any) (FcitxGroup, error) {
	if len(body) < 5 {
		return FcitxGroup{}, fmt.Errorf("%w: group info has %d fields", ErrProtocol, len(body))
	}
	layout, okLayout := body[2].(string)
	rows, okRows := body[4].([][]any)
	if !okLayout || !okRows {
		return FcitxGroup{}, fmt.Errorf("%w: group info types %T, %T", ErrProtocol, body[2], body[4])
	}
	g := FcitxGroup{DefaultLayout: layout, Methods: make([]FcitxInputMethod, 0, len(rows))}
	for _, row := range rows {
		m, err := decodeFcitxEntry(row)
		if err != nil {
			return FcitxGroup{}, err
		}
		g.Methods = append(g.Methods, m)
	}
	return g, nil
}

func decodeFcitxEntry(row []any) (FcitxInputMethod, error) {
	if len(row) < fcitxEntryArity {
		return FcitxInputMethod{}, fmt.Errorf("%w: input method entry has %d fields", ErrProtocol, len(row))
	}
	// Fields: unique name, name, native name, icon, label, language, addon, configurable, layout.
	idx := [...]int{0, 1, 4, 5, 6, 8}
	var s [len(idx)]string
	for i, at := range idx {
		v, ok := row[at].(string)
		if !ok {
			return FcitxInputMethod{}, fmt.Errorf("%w: input method field %d type %T", ErrProtocol, at, row[at])
		}
		s[i] = v
	}
	return FcitxInputMethod{Name: s[0], Title: s[1], Label: s[2], Language: s[3], Addon: s[4], Layout: s[5]}, nil
}
