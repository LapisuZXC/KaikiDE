package hypripc

import (
	"context"
	"fmt"
)

// Keyboard describes one keyboard from `j/devices`. Layout and Variant are the
// comma-separated xkb lists Hyprland reports, in layout order.
type Keyboard struct {
	Name              string `json:"name"`
	Layout            string `json:"layout"`
	Variant           string `json:"variant"`
	ActiveLayoutIndex int    `json:"active_layout_index"`
	ActiveKeymap      string `json:"active_keymap"`
	Main              bool   `json:"main"`
}

// Keyboards queries the keyboards Hyprland knows (`j/devices`).
func (c *Client) Keyboards(ctx context.Context) ([]Keyboard, error) {
	var out struct {
		Keyboards []Keyboard `json:"keyboards"`
	}
	if err := c.queryJSON(ctx, "j/devices", &out); err != nil {
		return nil, err
	}
	return out.Keyboards, nil
}

// CursorPos returns the cursor position in global layout coordinates (`j/cursorpos`).
func (c *Client) CursorPos(ctx context.Context) (int, int, error) {
	var out struct {
		X int `json:"x"`
		Y int `json:"y"`
	}
	if err := c.queryJSON(ctx, "j/cursorpos", &out); err != nil {
		return 0, 0, err
	}
	return out.X, out.Y, nil
}

// SwitchXKBLayout makes the xkb layout at index active on every keyboard, so the
// virtual keyboard of an input method follows the physical one.
func (c *Client) SwitchXKBLayout(ctx context.Context, index int) error {
	if index < 0 {
		return fmt.Errorf("%w: negative layout index %d", ErrCommandFailed, index)
	}
	return c.expectOK(ctx, fmt.Sprintf("/switchxkblayout all %d", index))
}
