package deploy

import (
	"fmt"
	"slices"
	"strings"
)

// ParseProfiles validates and normalizes deploy profile names into an ordered slice.
func ParseProfiles(raw []string) ([]string, error) {
	seen := make(map[string]bool)
	for _, entry := range raw {
		for _, tok := range strings.Split(entry, ",") {
			name := strings.TrimSpace(strings.ToLower(tok))
			if name == "" {
				continue
			}
			if name != ProfileBase && name != ProfileExtras {
				return nil, fmt.Errorf("%w %q (supported: base, extras; personal hobby profiles belong outside core KaikiDE per ADR-0005)", ErrUnknownProfile, name)
			}
			seen[name] = true
		}
	}
	if len(seen) == 0 || seen[ProfileExtras] {
		seen[ProfileBase] = true
	}
	out := []string{ProfileBase}
	if seen[ProfileExtras] {
		out = append(out, ProfileExtras)
	}
	return out, nil
}

func hasProfile(profiles []string, target string) bool {
	return slices.Contains(profiles, target)
}
