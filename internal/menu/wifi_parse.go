package menu

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// SplitNMCLIEscaped splits an `nmcli -t` line on unescaped colons,
// unescaping `\:` and `\\` inside field values such as SSIDs.
func SplitNMCLIEscaped(line string) []string {
	var fields []string
	var cur strings.Builder
	escaped := false

	for i := 0; i < len(line); i++ {
		ch := line[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == ':' {
			fields = append(fields, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if escaped {
		cur.WriteByte('\\')
	}
	fields = append(fields, cur.String())
	return fields
}

func parseSavedWiFiProfiles(raw string) map[string]struct{} {
	saved := make(map[string]struct{})
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := SplitNMCLIEscaped(line)
		if len(fields) >= 2 && fields[1] == "802-11-wireless" && fields[0] != "" {
			saved[fields[0]] = struct{}{}
		}
	}
	return saved
}

func parseWiFiList(raw string, saved map[string]struct{}) ([]WiFiNetwork, string) {
	bySSID := make(map[string]WiFiNetwork)
	activeSSID := ""

	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		fields := SplitNMCLIEscaped(line)
		if len(fields) < 4 {
			continue
		}
		ssid := strings.TrimSpace(fields[1])
		if ssid == "" {
			continue
		}
		net := buildWiFiNetwork(fields, ssid, saved)
		if net.Active {
			activeSSID = net.SSID
		}
		if prev, exists := bySSID[ssid]; !exists || preferWiFi(net, prev) {
			bySSID[ssid] = net
		}
	}

	networks := make([]WiFiNetwork, 0, len(bySSID))
	for _, net := range bySSID {
		networks = append(networks, net)
	}
	slices.SortFunc(networks, compareWiFiNetworks)
	return networks, activeSSID
}

func buildWiFiNetwork(fields []string, ssid string, saved map[string]struct{}) WiFiNetwork {
	active := strings.EqualFold(strings.TrimSpace(fields[0]), "yes")
	signal, _ := strconv.Atoi(strings.TrimSpace(fields[2]))
	security := strings.TrimSpace(fields[3])
	secured := security != "" && security != "--"
	_, isSaved := saved[ssid]
	return WiFiNetwork{
		SSID:     ssid,
		Active:   active,
		Signal:   signal,
		Security: security,
		Secured:  secured,
		Saved:    isSaved,
	}
}

func preferWiFi(cand, prev WiFiNetwork) bool {
	if cand.Active != prev.Active {
		return cand.Active
	}
	return cand.Signal > prev.Signal
}

func compareWiFiNetworks(a, b WiFiNetwork) int {
	if a.Active != b.Active {
		if a.Active {
			return -1
		}
		return 1
	}
	if n := cmp.Compare(b.Signal, a.Signal); n != 0 {
		return n
	}
	if n := cmp.Compare(strings.ToLower(a.SSID), strings.ToLower(b.SSID)); n != 0 {
		return n
	}
	return cmp.Compare(a.SSID, b.SSID)
}

func buildWiFiPickItems(state WiFiState) []PickItem {
	toggleLabel := "Turn Wi-Fi On"
	if state.Enabled {
		toggleLabel = "Turn Wi-Fi Off"
	}
	items := make([]PickItem, 0, len(state.Networks)+1)
	items = append(items, PickItem{
		ID:          "wifi:toggle",
		Label:       toggleLabel,
		Description: "Toggle wireless radio",
		Category:    "control",
	})
	for _, net := range state.Networks {
		items = append(items, PickItem{
			ID:          "ssid:" + net.SSID,
			Label:       net.SSID,
			Description: formatWiFiDescription(net),
			Category:    "network",
		})
	}
	return items
}

func formatWiFiDescription(net WiFiNetwork) string {
	parts := []string{fmt.Sprintf("%d%%", net.Signal)}
	if net.Active {
		parts = append(parts, "connected")
	}
	if net.Saved {
		parts = append(parts, "saved")
	}
	if net.Secured {
		parts = append(parts, net.Security)
	} else {
		parts = append(parts, "open")
	}
	return strings.Join(parts, " · ")
}
