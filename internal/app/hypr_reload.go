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
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

// packsChangedTimeout bounds the word to kaikid: the files are in place, and
// the command must not wait for a daemon that does not answer.
const packsChangedTimeout = 2 * time.Second

// refreshAfterPack brings the session in line with the files a pack apply, a
// pack removal, a switch or a rollback changed: Hyprland first, so that a shell
// that `tell` lets know then reads the binds as they are now.
func refreshAfterPack(ctx context.Context, actions []deploy.ActionResult, stderr io.Writer, tell func(context.Context)) {
	if !slices.ContainsFunc(actions, func(a deploy.ActionResult) bool { return slices.Contains(changedStatuses(), a.Status) }) {
		return
	}
	reloadHyprAfter(ctx, actions, stderr)
	if err := settlePluginServices(ctx, pluginsOf(actions)); err != nil {
		_, _ = fmt.Fprintf(stderr, "kaiki: plugin services: %v\n", err)
	}
	tell(ctx)
}

// tellKaikid has kaikid publish that packs changed.
func tellKaikid(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, packsChangedTimeout)
	defer cancel()
	// Without kaikid nobody is listening, and one from before this method
	// refuses it. Neither is the user's concern.
	_, _ = tryDaemonCall(ctx, protocol.MethodPacksChanged, nil, nil)
}

func changedStatuses() []string {
	return []string{"applied", "restored", "removed", "changed", "enabled", "disabled"}
}

// reloadHyprAfter has the Hyprland of this session read its config again when
// the actions of a pack apply or a rollback changed a file of it, so new binds
// work and removed ones go right away. Without a session there is nothing to
// say; a session that refuses is a warning, because the files are in place.
func reloadHyprAfter(ctx context.Context, actions []deploy.ActionResult, stderr io.Writer) {
	if !slices.ContainsFunc(actions, changedHyprConfig) {
		return
	}
	if !hasHyprConfig() {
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

// hasHyprConfig is asked before a reload: undoing the install takes
// hyprland.lua away, and a Hyprland that reloads without one writes a config
// of its own there.
func hasHyprConfig() bool {
	_, err := os.Stat(filepath.Join(kaikiConfigRoot(), "hypr", "hyprland.lua"))
	return err == nil
}

// hyprReloadTimeout bounds a reload nobody waits to see.
const hyprReloadTimeout = 2 * time.Second

// syncFeatureBinds writes the generated Hyprland file for the parts that are
// off and, when that changed it, has Hyprland read its config again.
func syncFeatureBinds(ctx context.Context) error {
	changed, err := buildDeployService().SyncHypr()
	if err != nil || !changed || !hasHyprConfig() {
		return err
	}
	client, _, _ := connectHyprFromEnv()
	if client == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, hyprReloadTimeout)
	defer cancel()
	if err := client.Reload(ctx); err != nil && !errors.Is(err, hypripc.ErrUnavailable) {
		return fmt.Errorf("hyprland did not reload its config: %w", err)
	}
	return nil
}

func changedHyprConfig(a deploy.ActionResult) bool {
	if !slices.Contains(changedStatuses(), a.Status) {
		return false
	}
	root := kaikiConfigRoot()
	return a.Path == filepath.Join(root, "kaiki", "generated", "hypr-kaiki.lua") ||
		(filepath.Ext(a.Path) == ".lua" && strings.HasPrefix(a.Path, filepath.Join(root, "hypr")+string(filepath.Separator)))
}
