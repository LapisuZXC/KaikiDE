package diag_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestHyprStateAndSorting(t *testing.T) {
	t.Parallel()

	hypr := &fakeHypr{
		version:  hypripc.VersionInfo{Tag: "v0.57.2"},
		monitors: []hypripc.Monitor{{Name: "eDP-1", Width: 1920, Height: 1080, Scale: 1.5}},
		layers:   []hypripc.LayerSurface{{Monitor: "eDP-1", Namespace: "waybar"}},
		binds:    []hypripc.Bind{{Modmask: 64, Key: "T", Dispatcher: "exec", Arg: "kitty"}},
		clients: []hypripc.ClientInfo{
			{Workspace: hypripc.Workspace{ID: 3}, PID: 300, Class: "firefox"},
			{Workspace: hypripc.Workspace{ID: 1}, PID: 200, Class: "kitty"},
			{Workspace: hypripc.Workspace{ID: 1}, PID: 100, Class: "nvim"},
		},
		configErrors: []string{"bad line"},
	}

	svc := diag.New(diag.Deps{Hypr: hypr})
	ctx := context.Background()

	state, err := svc.HyprState(ctx)
	if err != nil {
		t.Fatalf("HyprState failed: %v", err)
	}
	if len(state.Clients) != 3 || state.Clients[0].PID != 100 || state.Clients[1].PID != 200 || state.Clients[2].Workspace.ID != 3 {
		t.Errorf("Clients sorting = %+v, want ws1/100, ws1/200, ws3/300", state.Clients)
	}
}

func TestHyprVersionErrorsAndBinds(t *testing.T) {
	t.Parallel()

	svc := diag.New(diag.Deps{Hypr: &fakeHypr{
		version:      hypripc.VersionInfo{Tag: "v0.57.2"},
		binds:        []hypripc.Bind{{Modmask: 64, Key: "T", Dispatcher: "exec", Arg: "kitty"}},
		configErrors: []string{"bad line"},
	}})
	ctx := context.Background()

	if ver, err := svc.HyprVersion(ctx); err != nil || ver.Tag != "v0.57.2" {
		t.Errorf("HyprVersion = (%+v, %v)", ver, err)
	}
	if errs, err := svc.HyprErrors(ctx); err != nil || len(errs) != 1 || errs[0] != "bad line" {
		t.Errorf("HyprErrors = (%v, %v)", errs, err)
	}
	if binds, err := svc.HyprBinds(ctx); err != nil || len(binds) != 1 {
		t.Errorf("HyprBinds = (%v, %v)", binds, err)
	}
}

func TestHyprMethodsReturnUnavailableWhenClientNil(t *testing.T) {
	t.Parallel()

	svc := diag.New(diag.Deps{})
	ctx := context.Background()

	if _, err := svc.HyprState(ctx); !errors.Is(err, diag.ErrUnavailable) {
		t.Errorf("HyprState err = %v, want ErrUnavailable", err)
	}
	if _, err := svc.HyprMonitors(ctx); !errors.Is(err, diag.ErrUnavailable) {
		t.Errorf("HyprMonitors err = %v, want ErrUnavailable", err)
	}
	if _, err := svc.HyprLayers(ctx); !errors.Is(err, diag.ErrUnavailable) {
		t.Errorf("HyprLayers err = %v, want ErrUnavailable", err)
	}
	if _, err := svc.HyprErrors(ctx); !errors.Is(err, diag.ErrUnavailable) {
		t.Errorf("HyprErrors err = %v, want ErrUnavailable", err)
	}
}
