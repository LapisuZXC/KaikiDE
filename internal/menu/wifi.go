package menu

import (
	"context"
	"errors"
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

	profiles, err := wifiProfiles(ctx, runner)
	if err != nil {
		return WiFiState{}, err
	}
	listOut, listErrOut, listErr := runner.Run(ctx, nil, "nmcli", "-t", "-f", "ACTIVE,SSID,SIGNAL,SECURITY", "device", "wifi", "list")
	if listErr != nil {
		return WiFiState{}, formatCommandErr("nmcli wifi list", listErrOut, listErr)
	}
	networks, activeSSID := parseWiFiList(string(listOut), profiles)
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

// ConnectSavedWiFi activates the network's existing NetworkManager profile, which holds its password.
func (s *Service) ConnectSavedWiFi(ctx context.Context, ssid string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("%w: empty wifi ssid", ErrInvalidEntry)
	}
	runner, err := s.requireTool("nmcli")
	if err != nil {
		return err
	}
	uuid, err := wifiProfileFor(ctx, runner, ssid)
	if err != nil {
		return err
	}
	_, stderr, runErr := runner.Run(ctx, nil, "nmcli", "connection", "up", "uuid", uuid)
	if runErr != nil {
		return formatCommandErr("nmcli connection up "+ssid, stderr, runErr)
	}
	return nil
}

// ConnectWiFi connects to a network without a saved profile (with password when it is secured, or directly if open).
func (s *Service) ConnectWiFi(ctx context.Context, ssid, password string) error {
	if strings.TrimSpace(ssid) == "" {
		return fmt.Errorf("%w: empty wifi ssid", ErrInvalidEntry)
	}
	runner, err := s.requireTool("nmcli")
	if err != nil {
		return err
	}
	args := []string{"device", "wifi", "connect", ssid}
	var stdin []byte
	if password != "" {
		// Any user of the machine can read a process's arguments, so nmcli is
		// made to ask and gets the answer on stdin.
		args = append([]string{"--ask"}, args...)
		stdin = []byte(password + "\n")
	}
	_, stderr, runErr := runner.Run(ctx, stdin, "nmcli", args...)
	if runErr != nil {
		if errors.Is(runErr, ErrPasswordRefused) {
			// nmcli leaves the new profile behind. The menu would take the
			// network for a saved one and never ask for the password again.
			if uuid, err := wifiProfileFor(ctx, runner, ssid); err == nil {
				_, _, _ = runner.Run(ctx, nil, "nmcli", "connection", "delete", "uuid", uuid)
			}
			return fmt.Errorf("nmcli connect %s: %w", ssid, runErr)
		}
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
	uuid, err := wifiProfileFor(ctx, runner, ssid)
	if err != nil {
		return err
	}
	_, stderr, runErr := runner.Run(ctx, nil, "nmcli", "connection", "down", "uuid", uuid)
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

// wifiProfile is a saved NetworkManager connection. Its name says nothing sure
// about its network ("Home 1", or whatever the user renamed it to), so it is
// known by its SSID and addressed by its UUID.
type wifiProfile struct {
	uuid, ssid string
	active     bool
	lastUsed   int64
}

// wifiProfiles lists the saved Wi-Fi connections, for each network the one to
// use first: the active one, else the last used.
func wifiProfiles(ctx context.Context, runner CommandRunner) ([]wifiProfile, error) {
	out, stderr, err := runner.Run(ctx, nil, "nmcli", "-t", "-f", "UUID,TYPE,TIMESTAMP,ACTIVE", "connection", "show")
	if err != nil {
		return nil, formatCommandErr("nmcli connections", stderr, err)
	}
	profiles := parseWiFiProfiles(string(out))
	if len(profiles) == 0 {
		return nil, nil
	}
	// The list has no SSID column; only the details of a connection do.
	args := []string{"-t", "-f", "connection.uuid,802-11-wireless.ssid", "connection", "show"}
	for _, p := range profiles {
		args = append(args, "uuid", p.uuid)
	}
	out, stderr, err = runner.Run(ctx, nil, "nmcli", args...)
	if err != nil {
		return nil, formatCommandErr("nmcli connection details", stderr, err)
	}
	ssids := parseProfileSSIDs(string(out))
	for i := range profiles {
		profiles[i].ssid = ssids[profiles[i].uuid]
	}
	return profiles, nil
}

func wifiProfileFor(ctx context.Context, runner CommandRunner, ssid string) (string, error) {
	profiles, err := wifiProfiles(ctx, runner)
	if err != nil {
		return "", err
	}
	for _, p := range profiles {
		if p.ssid == strings.TrimSpace(ssid) {
			return p.uuid, nil
		}
	}
	return "", fmt.Errorf("%w: no saved connection for %q", ErrInvalidEntry, ssid)
}
