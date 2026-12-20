package theme

import (
	"path/filepath"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
)

// newWriteGuard is how theme targets write files they do not own outright,
// such as ~/.config/starship.toml: a theme switch rewrites them every time, so
// content KaikiDE did not write is kept as <file>.kaiki-backup first. The
// ledger in the state directory is shared with kaiki pack apply.
func newWriteGuard(deps Deps) *writeguard.Guard {
	ledger := ""
	if deps.StateDir != "" {
		ledger = filepath.Join(deps.StateDir, "written.json")
	}
	// KaikiDE's own directories hold nothing the user wrote by hand.
	var own []string
	for _, dir := range []string{deps.CacheDir, deps.StateDir, deps.DataDir, filepath.Join(deps.ConfigDir, "kaiki")} {
		if dir != "kaiki" {
			own = append(own, dir)
		}
	}
	return writeguard.New(ledger, own)
}
