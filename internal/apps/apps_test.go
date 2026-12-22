package apps_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/apps"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

type fakeHypr struct {
	clients    []hypripc.ClientInfo
	active     int
	focused    []string
	closed     []string
	workspaces []int
}

func (f *fakeHypr) Clients(context.Context) ([]hypripc.ClientInfo, error) { return f.clients, nil }
func (f *fakeHypr) ActiveWorkspace(context.Context) (hypripc.Workspace, error) {
	return hypripc.Workspace{ID: f.active}, nil
}
func (f *fakeHypr) FocusWindow(_ context.Context, a string) error {
	f.focused = append(f.focused, a)
	return nil
}
func (f *fakeHypr) FocusWorkspace(_ context.Context, id int) error {
	f.workspaces = append(f.workspaces, id)
	return nil
}
func (f *fakeHypr) CloseWindow(_ context.Context, a string) error {
	f.closed = append(f.closed, a)
	return nil
}

func client(addr string, ws int, wsName, class, title string) hypripc.ClientInfo {
	return hypripc.ClientInfo{Address: addr, Workspace: hypripc.Workspace{ID: ws, Name: wsName}, Class: class, Title: title}
}

func TestWindowsGroupsByWorkspace(t *testing.T) {
	t.Parallel()
	f := &fakeHypr{active: 2, clients: []hypripc.ClientInfo{
		client("0x3", 2, "2", "firefox", "Arch Wiki"),
		client("0x1", 1, "1", "kitty", "nvim"),
		client("0x2", 2, "2", "kitty", "htop"),
		client("0x4", 12, "12", "obs", "OBS"),
		client("0x5", -98, "special:magic", "kitty", "scratch"),
		// The shell's own panels and nameless helper windows are not apps.
		client("0x6", 3, "3", "org.quickshell", "KaikiDE · Theme Selector"),
		client("0x7", 3, "3", "", ""),
	}}
	snap, err := apps.New(f).Windows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.Active != 2 {
		t.Errorf("Active = %d, want 2", snap.Active)
	}
	var ids []int
	for _, g := range snap.Workspaces {
		ids = append(ids, g.ID)
	}
	// Workspaces 1-10 always, so the grid keeps its places; others after.
	if want := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 12, -98}; !slices.Equal(ids, want) {
		t.Fatalf("workspace ids = %v, want %v", ids, want)
	}
	two := snap.Workspaces[1]
	if len(two.Windows) != 2 || two.Windows[0].Address != "0x3" || two.Windows[1].Address != "0x2" {
		t.Errorf("workspace 2 = %+v, want firefox then kitty in Hyprland's order", two.Windows)
	}
	if len(snap.Workspaces[2].Windows) != 0 {
		t.Errorf("workspace 3 = %+v, want the shell's panel and the nameless window left out", snap.Workspaces[2].Windows)
	}
	if snap.Workspaces[11].Name != "magic" {
		t.Errorf("special workspace name = %q, want magic", snap.Workspaces[11].Name)
	}
	if snap.Count != 5 {
		t.Errorf("Count = %d, want 5", snap.Count)
	}
}

func TestFocusAndCloseOnlyListedWindows(t *testing.T) {
	t.Parallel()
	f := &fakeHypr{clients: []hypripc.ClientInfo{client("0x1", 1, "1", "kitty", "nvim"), client("0x6", 3, "3", "org.quickshell", "panel")}}
	svc := apps.New(f)
	ctx := context.Background()
	if err := svc.Focus(ctx, "0x1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Close(ctx, "0x1"); err != nil {
		t.Fatal(err)
	}
	for _, addr := range []string{"0x9", "0x6"} {
		if err := svc.Focus(ctx, addr); !errors.Is(err, apps.ErrNoWindow) {
			t.Errorf("Focus(%s) = %v, want ErrNoWindow", addr, err)
		}
		if err := svc.Close(ctx, addr); !errors.Is(err, apps.ErrNoWindow) {
			t.Errorf("Close(%s) = %v, want ErrNoWindow", addr, err)
		}
	}
	if !slices.Equal(f.focused, []string{"0x1"}) || !slices.Equal(f.closed, []string{"0x1"}) {
		t.Errorf("focused %v closed %v", f.focused, f.closed)
	}
}

// Any listed workspace can be switched to, empty ones of 1-10 included.
func TestSwitchToListedWorkspace(t *testing.T) {
	t.Parallel()
	f := &fakeHypr{clients: []hypripc.ClientInfo{client("0x4", 12, "12", "obs", "OBS")}}
	svc := apps.New(f)
	ctx := context.Background()
	for _, id := range []int{3, 12} {
		if err := svc.Workspace(ctx, id); err != nil {
			t.Errorf("Workspace(%d) = %v", id, err)
		}
	}
	for _, id := range []int{0, 11, -98} {
		if err := svc.Workspace(ctx, id); !errors.Is(err, apps.ErrNoWorkspace) {
			t.Errorf("Workspace(%d) = %v, want ErrNoWorkspace", id, err)
		}
	}
	if !slices.Equal(f.workspaces, []int{3, 12}) {
		t.Errorf("switched to %v", f.workspaces)
	}
}
