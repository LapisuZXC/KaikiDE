package hypripc

import "context"

// The states of Window.Fullscreen that are not 0.
const (
	WindowMaximized  = 1
	WindowFullscreen = 2
)

// FullscreenInView reports whether the monitor with the focus shows a
// fullscreen window. A maximized one leaves the bar in view and does not count.
func (c *Client) FullscreenInView(ctx context.Context) (bool, error) {
	mons, err := c.Monitors(ctx)
	if err != nil {
		return false, err
	}
	windows, err := c.Clients(ctx)
	if err != nil {
		return false, err
	}
	for _, m := range mons {
		if !m.Focused {
			continue
		}
		for _, w := range windows {
			if w.Fullscreen == WindowFullscreen && w.Workspace.ID == m.ActiveWorkspace.ID {
				return true, nil
			}
		}
	}
	return false, nil
}
