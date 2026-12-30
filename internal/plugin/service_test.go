package plugin_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/plugin"
)

func TestParseReadsAService(t *testing.T) {
	t.Parallel()
	for raw, memory := range map[string]int{
		`{"api": 2, "name": "Sync", "service": {"run": ["sync-notes", "--watch"]}}`:                128,
		`{"api": 2, "name": "Sync", "service": {"run": ["sync-notes", "--watch"], "memory": 512}}`: 512,
	} {
		m, err := plugin.Parse([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(m.Service.Run, []string{"sync-notes", "--watch"}) || m.Service.MemoryMiB() != memory {
			t.Errorf("%s: %+v", raw, m.Service)
		}
	}
}

func TestParseRefusesAService(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"api 1":           `{"api": 1, "name": "S", "service": {"run": ["a"]}}`,
		"no program":      `{"api": 2, "name": "S", "service": {}}`,
		"an empty list":   `{"api": 2, "name": "S", "service": {"run": []}}`,
		"a relative path": `{"api": 2, "name": "S", "service": {"run": ["bin/a"]}}`,
		"an option":       `{"api": 2, "name": "S", "service": {"run": ["--user"]}}`,
		"a hidden rune":   `{"api": 2, "name": "S", "service": {"run": ["a", "b\u202ec"]}}`,
		"too little":      `{"api": 2, "name": "S", "service": {"run": ["a"], "memory": 15}}`,
		"too much":        `{"api": 2, "name": "S", "service": {"run": ["a"], "memory": 1025}}`,
		"an unknown key":  `{"api": 2, "name": "S", "service": {"run": ["a"], "restart": "always"}}`,
	} {
		if _, err := plugin.Parse([]byte(raw)); !errors.Is(err, plugin.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
