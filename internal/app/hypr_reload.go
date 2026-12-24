package app

import (
	"context"
	"encoding/json"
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
// pack removal, a switch or a rollback changed: Hyprland first, so that a shell kaikid
// then tells about the change reads the binds as they are now.
func refreshAfterPack(ctx context.Context, actions []deploy.ActionResult, stderr io.Writer) {
	if !slices.ContainsFunc(actions, func(a deploy.ActionResult) bool { return slices.Contains(changedStatuses(), a.Status) }) {
		return
	}
	reloadHyprAfter(ctx, actions, stderr)
	ctx, cancel := context.WithTimeout(ctx, packsChangedTimeout)
	defer cancel()
	// Without kaikid nobody is listening, and one from before this method
	// refuses it. Neither is the user's concern.
	_, _ = tryDaemonCall(ctx, protocol.MethodPacksChanged, nil, nil)
}

func changedStatuses() []string {
	return []string{"applied", "restored", "removed", "changed", "enabled", "disabled"}
}

func (d *daemonRuntime) registerPacksHandlers() {
	d.srv.Handle(protocol.MethodPacksChanged, func(context.Context, json.RawMessage) (any, *protocol.RPCError) {
		d.publishEvent(protocol.TopicPacks, "changed", nil)
		return struct{}{}, nil
	})
}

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
	if !slices.Contains(changedStatuses(), a.Status) {
		return false
	}
	root := kaikiConfigRoot()
	return a.Path == filepath.Join(root, "kaiki", "generated", "hypr-kaiki.lua") ||
		(filepath.Ext(a.Path) == ".lua" && strings.HasPrefix(a.Path, filepath.Join(root, "hypr")+string(filepath.Separator)))
}
