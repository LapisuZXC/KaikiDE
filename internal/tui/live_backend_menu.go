package tui

import (
	"context"
	"fmt"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
)

// Keybinds delegates keybind lookup to menu.Service.
func (b *LiveBackend) Keybinds(ctx context.Context, query string) ([]menu.KeybindEntry, error) {
	if b.deps.Menu == nil {
		return nil, fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.Keybinds(ctx, menu.CategoryAll, query)
}

// RunKeybind executes a keybind action via menu.Service.
func (b *LiveBackend) RunKeybind(ctx context.Context, entry menu.KeybindEntry) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.RunKeybind(ctx, entry)
}

// WiFiStatus queries Wi-Fi state via menu.Service.
func (b *LiveBackend) WiFiStatus(ctx context.Context) (menu.WiFiState, error) {
	if b.deps.Menu == nil {
		return menu.WiFiState{}, fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.WiFiStatus(ctx)
}

// ToggleWiFi toggles the Wi-Fi radio via menu.Service.
func (b *LiveBackend) ToggleWiFi(ctx context.Context, enable bool) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ToggleWiFi(ctx, enable)
}

// ConnectWiFi joins a new Wi-Fi network via menu.Service.
func (b *LiveBackend) ConnectWiFi(ctx context.Context, ssid, password string) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ConnectWiFi(ctx, ssid, password)
}

// ConnectSavedWiFi activates a saved Wi-Fi profile via menu.Service.
func (b *LiveBackend) ConnectSavedWiFi(ctx context.Context, ssid string) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ConnectSavedWiFi(ctx, ssid)
}

// DisconnectWiFi disconnects the active Wi-Fi network via menu.Service.
func (b *LiveBackend) DisconnectWiFi(ctx context.Context, ssid string) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.DisconnectWiFi(ctx, ssid)
}

// PowerActions returns available power menu actions.
func (b *LiveBackend) PowerActions() []menu.PowerAction {
	return menu.PowerActions()
}

// ExecutePower runs a power action via menu.Service.
func (b *LiveBackend) ExecutePower(ctx context.Context, id string, confirmed bool) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ExecutePower(ctx, id, confirmed)
}

// ClipList queries clipboard history via menu.Service.
func (b *LiveBackend) ClipList(ctx context.Context) ([]menu.ClipEntry, error) {
	if b.deps.Menu == nil {
		return nil, fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ClipList(ctx)
}

// ClipCopy copies a clipboard entry via menu.Service.
func (b *LiveBackend) ClipCopy(ctx context.Context, rawLine string) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ClipCopy(ctx, rawLine)
}

// ClipDelete deletes a clipboard entry via menu.Service.
func (b *LiveBackend) ClipDelete(ctx context.Context, rawLine string) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ClipDelete(ctx, rawLine)
}

// ClipWipe clears clipboard history via menu.Service.
func (b *LiveBackend) ClipWipe(ctx context.Context) error {
	if b.deps.Menu == nil {
		return fmt.Errorf("%w: menu service unavailable", ErrNoBackend)
	}
	return b.deps.Menu.ClipWipe(ctx)
}
