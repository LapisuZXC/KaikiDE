package hypripc_test

import (
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestFullscreenInView(t *testing.T) {
	const monitors = `[{"id":0,"name":"A","focused":false,"activeWorkspace":{"id":1}},{"id":1,"name":"B","focused":true,"activeWorkspace":{"id":2}}]`
	for name, tc := range map[string]struct {
		clients string
		want    bool
	}{
		"fullscreen with the focus":     {`[{"workspace":{"id":2},"fullscreen":2}]`, true},
		"on the other monitor":          {`[{"workspace":{"id":1},"fullscreen":2}]`, false},
		"on a workspace out of view":    {`[{"workspace":{"id":3},"fullscreen":2}]`, false},
		"maximized, the bar is in view": {`[{"workspace":{"id":2},"fullscreen":1}]`, false},
		"no window":                     {`[]`, false},
	} {
		t.Run(name, func(t *testing.T) {
			sock, _, _ := startFakeHypr(t, func(cmd string) string {
				if cmd == "j/monitors" {
					return monitors
				}
				return tc.clients
			})
			got, err := hypripc.NewClient(sock).FullscreenInView(t.Context())
			if err != nil || got != tc.want {
				t.Errorf("FullscreenInView = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}
