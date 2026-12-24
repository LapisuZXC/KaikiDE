package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

// reloadHyprAfter has the Hyprland of this session read its config again when
// the actions of a pack apply or a rollback changed a file of it, so new binds
// work and removed ones go right away. Without a session there is nothing to
// say; a session that refuses is a warning, because the files are in place.
func reloadHyprAfter(ctx context.Context, actions []deploy.ActionResult, stderr io.Writer) {
	if !slices.ContainsFunc(actions, changedHyprConfig) {
		return
	}
	// Undoing the install takes hyprland.lua away, and a Hyprland that reloads
	// without one writes a config of its own there.
	if _, err := os.Stat(filepath.Join(kaikiConfigRoot(), "hypr", "hyprland.lua")); err != nil {
		return
	}
	client, _, _ := connectHyprFromEnv()
	if client == nil {
		return
	}
	if err := client.Reload(ctx); err != nil && !errors.Is(err, hypripc.ErrUnavailable) {
		_, _ = fmt.Fprintf(stderr, "kaiki: Hyprland did not reload its config: %v\n", err)
	}
}

func changedHyprConfig(a deploy.ActionResult) bool {
	if !slices.Contains([]string{"applied", "restored", "removed"}, a.Status) {
		return false
	}
	root := kaikiConfigRoot()
	return a.Path == filepath.Join(root, "kaiki", "generated", "hypr-kaiki.lua") ||
		(filepath.Ext(a.Path) == ".lua" && strings.HasPrefix(a.Path, filepath.Join(root, "hypr")+string(filepath.Separator)))
}
