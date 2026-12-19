package menu

import (
	"context"
	"fmt"
	"strings"
)

// WiFiNetwork describes a visible Wi-Fi network from `nmcli -t`.
type WiFiNetwork struct {
	SSID     string `json:"ssid"`
	Active   bool   `json:"active"`
	Signal   int    `json:"signal"`
	Security string `json:"security"`
	Secured  bool   `json:"secured"`
	Saved    bool   `json:"saved"`
}

// WiFiState holds adapter state and the sorted list of visible networks.
type WiFiState struct {
	Enabled    bool          `json:"enabled"`
	ActiveSSID string        `json:"active_ssid,omitempty"`
	Networks   []WiFiNetwork `json:"networks"`
}

// WiFiStatus queries Wi-Fi radio state, saved profiles, and available networks via `nmcli`.
func (s *Service) WiFiStatus(ctx context.Context) (WiFiState, error) {
	runner, err := s.requireTool("nmcli")
	if err != nil {
		return WiFiState{}, err
	}
	out, stderr, runErr := runner.Run(ctx, nil, "nmcli", "-t", "-f", "WIFI", "g")
	if runErr != nil {
		return WiFiState{}, formatCommandErr("nmcli wifi state", stderr, runErr)
	}
	enabled := strings.EqualFold(strings.TrimSpace(string(out)), "enabled")
	if !enabled {
		return WiFiState{Enabled: false, Networks: []WiFiNetwork{}}, nil
	}

	saved, err := s.savedWiFiProfiles(ctx, runner)
	if err != nil {
		return WiFiState{}, err
	}
	listOut, listErrOut, listErr := runner.Run(ctx, nil, "nmcli", "-t", "-f", "ACTIVE,SSID,SIGNAL,SECURITY", "device", "wifi", "list")
	if listErr != nil {
		return WiFiState{}, formatCommandErr("nmcli wifi list", listErrOut, listErr)
	}
	networks, activeSSID := parseWiFiList(string(listOut), saved)
	return WiFiState{
		Enabled:    true,
		ActiveSSID: activeSSID,
		Networks:   networks,
	}, nil
}

// ToggleWiFi enables or disables the Wi-Fi radio via `nmcli radio wifi`.
func (s *Service) ToggleWiFi(ctx context.Context, enable bool) error {
	runner, err := s.requireTool("nmcli")
	if err != nil {
		return err
	}
	mode := "off"
	if enable {
		mode = "on"
	}
	_, stderr, runErr := runner.Run(ctx, nil, "nmcli", "radio", "wifi", mode)
	if runErr != nil {
		return formatCommandErr("nmcli radio wifi "+mode, stderr, runErr)
	}
	return nil
}

// ConnectSavedWiFi activates an existing NetworkManager profile without passing a password argument.
func (s *Service) ConnectSavedWiFi(ctx context.Context, ssid string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("%w: empty wifi ssid", ErrInvalidEntry)
	}
	runner, err := s.requireTool("nmcli")
	if err != nil {
		return err
	}
	_, stderr, runErr := runner.Run(ctx, nil, "nmcli", "connection", "up", "id", ssid)
	if runErr != nil {
		return formatCommandErr("nmcli connection up "+ssid, stderr, runErr)
	}
	return nil
}

// ConnectWiFi connects to the given SSID (with password for new secured networks, or directly if open).
func (s *Service) ConnectWiFi(ctx context.Context, ssid, password string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("%w: empty wifi ssid", ErrInvalidEntry)
	}
	runner, err := s.requireTool("nmcli")
	if err != nil {
		return err
	}
	args := []string{"device", "wifi", "connect", ssid}
	if password != "" {
		args = append(args, "password", password)
	}
	_, stderr, runErr := runner.Run(ctx, nil, "nmcli", args...)
	if runErr != nil {
		return formatCommandErr("nmcli connect "+ssid, stderr, runErr)
	}
	return nil
}

// DisconnectWiFi disconnects the active connection matching SSID.
func (s *Service) DisconnectWiFi(ctx context.Context, ssid string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("%w: empty wifi ssid", ErrInvalidEntry)
	}
	runner, err := s.requireTool("nmcli")
	if err != nil {
		return err
	}
	_, stderr, runErr := runner.Run(ctx, nil, "nmcli", "connection", "down", "id", ssid)
	if runErr != nil {
		return formatCommandErr("nmcli disconnect "+ssid, stderr, runErr)
	}
	return nil
}

// RunWiFiMenu runs interactive Wi-Fi network selection, radio toggling, and password prompting.
func (s *Service) RunWiFiMenu(ctx context.Context) (string, error) {
	picker, err := s.requirePicker()
	if err != nil {
		return "", err
	}
	state, err := s.WiFiStatus(ctx)
	if err != nil {
		return "", err
	}
	items := buildWiFiPickItems(state)
	picked, err := picker.Pick(ctx, "Wi-Fi", items)
	if err != nil {
		return "", err
	}
	if picked.ID == "wifi:toggle" {
		if err := s.ToggleWiFi(ctx, !state.Enabled); err != nil {
			return "", err
		}
		if state.Enabled {
			return "Wi-Fi disabled", nil
		}
		return "Wi-Fi enabled", nil
	}
	return s.handleWiFiSelection(ctx, picker, state.Networks, picked.ID)
}

func (s *Service) handleWiFiSelection(ctx context.Context, picker Picker, networks []WiFiNetwork, id string) (string, error) {
	ssid, ok := strings.CutPrefix(id, "ssid:")
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidEntry, id)
	}
	net, found := findWiFiNetwork(networks, ssid)
	if !found {
		return "", fmt.Errorf("%w: network %q not found", ErrInvalidEntry, ssid)
	}
	return s.applyWiFiSelection(ctx, picker, net)
}

func findWiFiNetwork(networks []WiFiNetwork, ssid string) (WiFiNetwork, bool) {
	for _, net := range networks {
		if net.SSID == ssid {
			return net, true
		}
	}
	return WiFiNetwork{}, false
}

func (s *Service) applyWiFiSelection(ctx context.Context, picker Picker, net WiFiNetwork) (string, error) {
	if net.Active {
		if err := s.DisconnectWiFi(ctx, net.SSID); err != nil {
			return "", err
		}
		return "Disconnected from " + net.SSID, nil
	}
	if net.Saved {
		if err := s.ConnectSavedWiFi(ctx, net.SSID); err != nil {
			return "", err
		}
		return "Connected to " + net.SSID, nil
	}
	password := ""
	if net.Secured {
		secret, err := picker.PromptSecret(ctx, "Password for "+net.SSID)
		if err != nil {
			return "", err
		}
		password = secret
	}
	if err := s.ConnectWiFi(ctx, net.SSID, password); err != nil {
		return "", err
	}
	return "Connected to " + net.SSID, nil
}

func (s *Service) savedWiFiProfiles(ctx context.Context, runner CommandRunner) (map[string]struct{}, error) {
	out, stderr, err := runner.Run(ctx, nil, "nmcli", "-t", "-f", "NAME,TYPE", "connection", "show")
	if err != nil {
		return nil, formatCommandErr("nmcli connections", stderr, err)
	}
	return parseSavedWiFiProfiles(string(out)), nil
}
