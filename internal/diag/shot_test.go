package diag_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/diag"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

func TestShotWindowSwitchesAndAlwaysRestoresWorkspace(t *testing.T) {
	t.Parallel()

	hypr := &fakeHypr{
		activeWS: hypripc.Workspace{ID: 1, Name: "1"},
		clients: []hypripc.ClientInfo{
			{Class: "kitty", Title: "dev", At: [2]int{12, 50}, Size: [2]int{800, 600}, Workspace: hypripc.Workspace{ID: 4}},
		},
	}
	runner := &fakeRunner{}
	svc := diag.New(diag.Deps{
		Hypr:           hypr,
		Runner:         runner,
		WaitAfterFocus: func(context.Context) error { return nil },
	})

	res, err := svc.ShotWindow(context.Background(), "kitty", "/tmp/out.png")
	if err != nil {
		t.Fatalf("ShotWindow failed: %v", err)
	}
	if res.Geometry != "12,50 800x600" || res.Workspace != 4 {
		t.Errorf("ShotResult = %+v, want geom 12,50 800x600 ws 4", res)
	}
	if len(hypr.focusedWS) != 2 || hypr.focusedWS[0] != 4 || hypr.focusedWS[1] != 1 {
		t.Errorf("focusedWS = %v, want [4 1]", hypr.focusedWS)
	}
	if len(runner.calls) != 1 || runner.calls[0].name != "grim" {
		t.Fatalf("runner calls = %+v, want single grim call", runner.calls)
	}
}

func TestShotWindowRestoresWorkspaceEvenWhenGrimFails(t *testing.T) {
	t.Parallel()

	hypr := &fakeHypr{
		activeWS: hypripc.Workspace{ID: 2},
		clients: []hypripc.ClientInfo{
			{Class: "thunar", At: [2]int{0, 40}, Size: [2]int{1000, 600}, Workspace: hypripc.Workspace{ID: 5}},
		},
	}
	runner := &fakeRunner{
		fn: func(string, ...string) (string, string, error) { return "", "capture failed", diag.ErrCommandFailed },
	}
	svc := diag.New(diag.Deps{
		Hypr:           hypr,
		Runner:         runner,
		WaitAfterFocus: func(context.Context) error { return nil },
	})

	_, err := svc.ShotWindow(context.Background(), "thunar", "/tmp/fail.png")
	if err == nil {
		t.Fatal("expected ShotWindow to fail when grim fails")
	}
	if len(hypr.focusedWS) != 2 || hypr.focusedWS[0] != 5 || hypr.focusedWS[1] != 2 {
		t.Errorf("focusedWS = %v, want [5 2] (workspace restored on error)", hypr.focusedWS)
	}
}

func TestShotLayerAndScreen(t *testing.T) {
	t.Parallel()

	hypr := &fakeHypr{
		layers: []hypripc.LayerSurface{
			{Monitor: "eDP-1", Namespace: "waybar", X: 0, Y: 0, W: 1280, H: 36},
		},
	}
	runner := &fakeRunner{}
	svc := diag.New(diag.Deps{Hypr: hypr, Runner: runner})

	if _, err := svc.ShotScreen(context.Background(), "/tmp/s.png"); err != nil {
		t.Fatalf("ShotScreen failed: %v", err)
	}
	res, err := svc.ShotLayer(context.Background(), "waybar", "/tmp/l.png")
	if err != nil {
		t.Fatalf("ShotLayer failed: %v", err)
	}
	if res.Geometry != "0,0 1280x36" {
		t.Errorf("layer geom = %q, want 0,0 1280x36", res.Geometry)
	}
	if _, err := svc.ShotLayer(context.Background(), "missing", "/tmp/x.png"); !errors.Is(err, diag.ErrNotFound) {
		t.Errorf("missing layer err = %v, want ErrNotFound", err)
	}
}

func TestShotWindowSameWorkspaceTitleAndWaitFailure(t *testing.T) {
	t.Parallel()

	t.Run("same workspace does not switch and matches title", func(t *testing.T) {
		t.Parallel()
		hypr := &fakeHypr{
			activeWS: hypripc.Workspace{ID: 3},
			clients: []hypripc.ClientInfo{
				{Class: "app", Title: "Kaiki Notes", At: [2]int{0, 0}, Size: [2]int{500, 400}, Workspace: hypripc.Workspace{ID: 3}},
			},
		}
		svc := diag.New(diag.Deps{Hypr: hypr, Runner: &fakeRunner{}})
		res, err := svc.ShotWindow(context.Background(), "kaiki notes", "/tmp/w.png")
		if err != nil || res.Geometry != "0,0 500x400" {
			t.Fatalf("ShotWindow = (%+v, %v)", res, err)
		}
		if len(hypr.focusedWS) != 0 {
			t.Errorf("focusedWS = %v, want empty (no switch)", hypr.focusedWS)
		}
	})

	t.Run("missing window returns ErrNotFound", func(t *testing.T) {
		t.Parallel()
		svc := diag.New(diag.Deps{Hypr: &fakeHypr{}, Runner: &fakeRunner{}})
		if _, err := svc.ShotWindow(context.Background(), "ghost", "/tmp/g.png"); !errors.Is(err, diag.ErrNotFound) {
			t.Errorf("err = %v, want ErrNotFound", err)
		}
	})

	t.Run("wait failure still restores workspace", func(t *testing.T) {
		t.Parallel()
		hypr := &fakeHypr{
			activeWS: hypripc.Workspace{ID: 1},
			clients: []hypripc.ClientInfo{
				{Class: "kitty", At: [2]int{0, 0}, Size: [2]int{100, 100}, Workspace: hypripc.Workspace{ID: 6}},
			},
		}
		svc := diag.New(diag.Deps{
			Hypr:           hypr,
			Runner:         &fakeRunner{},
			WaitAfterFocus: func(context.Context) error { return context.Canceled },
		})
		if _, err := svc.ShotWindow(context.Background(), "kitty", "/tmp/c.png"); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
		if len(hypr.focusedWS) != 2 || hypr.focusedWS[0] != 6 || hypr.focusedWS[1] != 1 {
			t.Errorf("focusedWS = %v, want [6 1]", hypr.focusedWS)
		}
	})
}
