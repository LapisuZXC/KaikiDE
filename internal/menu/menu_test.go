package menu_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypripc"
)

type runCall struct {
	name  string
	args  []string
	stdin []byte
}

type fakeRunner struct {
	bins    map[string]bool
	calls   []runCall
	handler func(name string, args []string, stdin []byte) ([]byte, []byte, error)
}

func (f *fakeRunner) LookPath(file string) (string, error) {
	if f.bins != nil && f.bins[file] {
		return "/usr/bin/" + file, nil
	}
	return "", os.ErrNotExist
}

func (f *fakeRunner) Run(_ context.Context, stdin []byte, name string, args ...string) ([]byte, []byte, error) {
	f.calls = append(f.calls, runCall{
		name:  name,
		args:  append([]string(nil), args...),
		stdin: append([]byte(nil), stdin...),
	})
	if f.handler == nil {
		return nil, nil, nil
	}
	return f.handler(name, args, stdin)
}

type fakeHypr struct {
	binds    []hypripc.Bind
	bindsErr error
	execCmds []string
	execErr  error
	exitCnt  int
	exitErr  error
}

func (f *fakeHypr) Binds(_ context.Context) ([]hypripc.Bind, error) {
	return f.binds, f.bindsErr
}

func (f *fakeHypr) Exec(_ context.Context, cmd string) error {
	f.execCmds = append(f.execCmds, cmd)
	return f.execErr
}

func (f *fakeHypr) Exit(_ context.Context) error {
	f.exitCnt++
	return f.exitErr
}

type fakePicker struct {
	pickID       string
	pickErr      error
	confirm      bool
	confirmOn    bool
	secret       string
	secretErr    error
	secretCalled bool
	lastItems    []menu.PickItem
}

func (f *fakePicker) Pick(_ context.Context, _ string, items []menu.PickItem) (menu.PickItem, error) {
	f.lastItems = append([]menu.PickItem(nil), items...)
	if f.pickErr != nil {
		return menu.PickItem{}, f.pickErr
	}
	for _, it := range items {
		if it.ID == f.pickID {
			return it, nil
		}
	}
	return menu.PickItem{ID: f.pickID}, nil
}

func (f *fakePicker) Confirm(_ context.Context, _ string) (bool, error) {
	f.confirmOn = true
	return f.confirm, nil
}

func (f *fakePicker) PromptSecret(_ context.Context, _ string) (string, error) {
	f.secretCalled = true
	return f.secret, f.secretErr
}

func TestSplitNMCLIEscaped(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want []string
	}{
		{name: "plain", in: "yes:HomeNet:82:WPA2", want: []string{"yes", "HomeNet", "82", "WPA2"}},
		{name: "escaped colon", in: `no:Cafe\:2.4G\:Guest:64:WPA2 WPA3`, want: []string{"no", "Cafe:2.4G:Guest", "64", "WPA2 WPA3"}},
		{name: "escaped backslash", in: `no:Corp\\:45:WPA2`, want: []string{"no", `Corp\`, "45", "WPA2"}},
		{name: "trailing backslash", in: `a:b\`, want: []string{"a", `b\`}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := menu.SplitNMCLIEscaped(tc.in)
			if !slices.Equal(got, tc.want) {
				t.Errorf("SplitNMCLIEscaped(%q) = %#v, want %#v", tc.in, got, tc.want)
			}
		})
	}
}

func TestPowerConfirmationGuard(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{bins: map[string]bool{"systemctl": true}}
	hypr := &fakeHypr{}
	svc := menu.NewService(menu.Deps{Runner: runner, Hypr: hypr})
	ctx := context.Background()

	for _, id := range []string{"logout", "reboot", "poweroff"} {
		if err := svc.ExecutePower(ctx, id, false); !errors.Is(err, menu.ErrConfirmationRequired) {
			t.Errorf("ExecutePower(%q, false) = %v, want ErrConfirmationRequired", id, err)
		}
	}
	if hypr.exitCnt != 0 || len(runner.calls) != 0 {
		t.Fatalf("unconfirmed destructive calls must not execute: exit=%d calls=%v", hypr.exitCnt, runner.calls)
	}
	if err := svc.ExecutePower(ctx, "cancel", false); !errors.Is(err, menu.ErrCanceled) {
		t.Errorf("ExecutePower(cancel) = %v, want ErrCanceled", err)
	}
	if err := svc.ExecutePower(ctx, "explode", true); !errors.Is(err, menu.ErrInvalidAction) {
		t.Errorf("ExecutePower(explode) = %v, want ErrInvalidAction", err)
	}
}

func TestPowerExecutionCommands(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{bins: map[string]bool{"systemctl": true, "loginctl": true}}
	hypr := &fakeHypr{}
	svc := menu.NewService(menu.Deps{Runner: runner, Hypr: hypr})
	ctx := context.Background()

	for _, tc := range []struct {
		id      string
		confirm bool
	}{
		{"logout", true},
		{"lock", false},
		{"suspend", false},
		{"reboot", true},
		{"poweroff", true},
	} {
		if err := svc.ExecutePower(ctx, tc.id, tc.confirm); err != nil {
			t.Fatalf("ExecutePower(%q, %t): %v", tc.id, tc.confirm, err)
		}
	}
	if hypr.exitCnt != 1 {
		t.Errorf("hypr.Exit calls = %d, want 1", hypr.exitCnt)
	}
	wantCmds := []string{"loginctl lock-session", "systemctl suspend", "systemctl reboot", "systemctl poweroff"}
	assertRunnerCommands(t, runner.calls, wantCmds)
}

func TestPowerLockPrefersLoginctlWhenHypridleRunning(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// When pidof hypridle succeeds, loginctl lock-session runs before direct hyprlock.
	withIdle := &fakeRunner{
		bins: map[string]bool{"pidof": true, "loginctl": true, "hyprlock": true},
		handler: func(name string, args []string, _ []byte) ([]byte, []byte, error) {
			if name == "pidof" && slices.Equal(args, []string{"hypridle"}) {
				return []byte("1234\n"), nil, nil
			}
			return nil, nil, nil
		},
	}
	if err := menu.NewService(menu.Deps{Runner: withIdle}).ExecutePower(ctx, menu.PowerLock, false); err != nil {
		t.Fatalf("ExecutePower(lock) with hypridle running: %v", err)
	}
	assertRunnerCommands(t, withIdle.calls, []string{"pidof hypridle", "loginctl lock-session"})

	// When pidof hypridle fails (not running), direct hyprlock executes.
	withoutIdle := &fakeRunner{
		bins: map[string]bool{"pidof": true, "loginctl": true, "hyprlock": true},
		handler: func(name string, args []string, _ []byte) ([]byte, []byte, error) {
			if name == "pidof" && slices.Equal(args, []string{"hypridle"}) {
				return nil, nil, errors.New("exit status 1")
			}
			return nil, nil, nil
		},
	}
	if err := menu.NewService(menu.Deps{Runner: withoutIdle}).ExecutePower(ctx, menu.PowerLock, false); err != nil {
		t.Fatalf("ExecutePower(lock) without hypridle: %v", err)
	}
	assertRunnerCommands(t, withoutIdle.calls, []string{"pidof hypridle", "hyprlock"})
}

func TestRunPowerMenuFlow(t *testing.T) {
	t.Parallel()

	runner := &fakeRunner{bins: map[string]bool{"systemctl": true}}
	declined := &fakePicker{pickID: "reboot", confirm: false}
	svcDeclined := menu.NewService(menu.Deps{Runner: runner, Picker: declined})
	if _, err := svcDeclined.RunPowerMenu(context.Background()); !errors.Is(err, menu.ErrCanceled) {
		t.Fatalf("declined reboot err = %v, want ErrCanceled", err)
	}
	if !declined.confirmOn || len(runner.calls) != 0 {
		t.Fatalf("expected confirm prompt and zero calls, confirm=%t calls=%v", declined.confirmOn, runner.calls)
	}

	accepted := &fakePicker{pickID: "reboot", confirm: true}
	svcAccepted := menu.NewService(menu.Deps{Runner: runner, Picker: accepted})
	act, err := svcAccepted.RunPowerMenu(context.Background())
	if err != nil || act.ID != "reboot" {
		t.Fatalf("accepted reboot = (%+v, %v), want reboot", act, err)
	}
	assertRunnerCommands(t, runner.calls, []string{"systemctl reboot"})
}

func TestWiFiStatusDedupSortAndEscapes(t *testing.T) {
	t.Parallel()

	runner := newFakeWiFiRunner(strings.Join([]string{
		"no::90:WPA2",
		"no:GuestOpen:55:--",
		"no:Cafe\\:5G:40:WPA2",
		"no:Cafe\\:5G:78:WPA2",
		"yes:OfficeNet:60:WPA2",
		"no:OfficeNet:88:WPA2",
	}, "\n")+"\n", savedWiFi{uuid: "u-cafe", ssid: "Cafe:5G"})

	state, err := menu.NewService(menu.Deps{Runner: runner}).WiFiStatus(context.Background())
	if err != nil {
		t.Fatalf("WiFiStatus: %v", err)
	}
	if !state.Enabled || state.ActiveSSID != "OfficeNet" || len(state.Networks) != 3 {
		t.Fatalf("WiFiState = %+v, want enabled OfficeNet with 3 networks", state)
	}
	assertWiFiNetwork(t, state.Networks[0], "OfficeNet", true, 60, false, true)
	assertWiFiNetwork(t, state.Networks[1], "Cafe:5G", false, 78, true, true)
	assertWiFiNetwork(t, state.Networks[2], "GuestOpen", false, 55, false, false)
}

func TestWiFiMenuConnectWithPassword(t *testing.T) {
	t.Parallel()

	runner := newFakeWiFiRunner("yes:ActiveNet:70:WPA2\nno:NewSecure:85:WPA2\n", savedWiFi{uuid: "u-saved", ssid: "SavedNet"})
	picker := &fakePicker{pickID: "ssid:NewSecure", secret: "s3cr3t"}
	msg, err := menu.NewService(menu.Deps{Runner: runner, Picker: picker}).RunWiFiMenu(context.Background())
	if err != nil || msg != "Connected to NewSecure" {
		t.Fatalf("RunWiFiMenu = (%q, %v), want Connected to NewSecure", msg, err)
	}
	// Arguments are readable by every user of the machine; stdin is not.
	wantArgs := []string{"--ask", "device", "wifi", "connect", "NewSecure"}
	if last := runner.calls[len(runner.calls)-1]; !slices.Equal(last.args, wantArgs) || string(last.stdin) != "s3cr3t\n" {
		t.Errorf("connect = %v with stdin %q, want %v with the password on stdin", last.args, last.stdin, wantArgs)
	}
}

func TestWiFiMenuDisconnectToggleAndUnavailable(t *testing.T) {
	t.Parallel()

	runner := newFakeWiFiRunner("yes:ActiveNet:70:WPA2\n", savedWiFi{uuid: "u-active", ssid: "ActiveNet", active: true})
	msg, err := menu.NewService(menu.Deps{Runner: runner, Picker: &fakePicker{pickID: "ssid:ActiveNet"}}).RunWiFiMenu(context.Background())
	if err != nil || msg != "Disconnected from ActiveNet" {
		t.Fatalf("disconnect = (%q, %v)", msg, err)
	}
	if last := runner.calls[len(runner.calls)-1]; !slices.Equal(last.args, []string{"connection", "down", "uuid", "u-active"}) {
		t.Errorf("disconnect args = %v", last.args)
	}

	runnerToggle := newFakeWiFiRunner("yes:ActiveNet:70:WPA2\n")
	msg, err = menu.NewService(menu.Deps{Runner: runnerToggle, Picker: &fakePicker{pickID: "wifi:toggle"}}).RunWiFiMenu(context.Background())
	if err != nil || msg != "Wi-Fi disabled" {
		t.Fatalf("toggle = (%q, %v)", msg, err)
	}

	if _, err := menu.NewService(menu.Deps{Runner: &fakeRunner{}}).WiFiStatus(context.Background()); !errors.Is(err, menu.ErrUnavailable) {
		t.Errorf("missing nmcli err = %v, want ErrUnavailable", err)
	}
}

func TestWiFiDisabledToggleOn(t *testing.T) {
	t.Parallel()

	disabledRunner := &fakeRunner{
		bins: map[string]bool{"nmcli": true},
		handler: func(_ string, args []string, _ []byte) ([]byte, []byte, error) {
			if strings.Join(args, " ") == "-t -f WIFI g" {
				return []byte("disabled\n"), nil, nil
			}
			return nil, nil, nil
		},
	}
	msg, err := menu.NewService(menu.Deps{Runner: disabledRunner, Picker: &fakePicker{pickID: "wifi:toggle"}}).RunWiFiMenu(context.Background())
	if err != nil || msg != "Wi-Fi enabled" {
		t.Fatalf("disabled toggle = (%q, %v), want Wi-Fi enabled", msg, err)
	}
	if last := disabledRunner.calls[len(disabledRunner.calls)-1]; !slices.Equal(last.args, []string{"radio", "wifi", "on"}) {
		t.Errorf("toggle on args = %v", last.args)
	}
}

func TestWiFiSavedAndOpenConnect(t *testing.T) {
	t.Parallel()

	savedRunner := newFakeWiFiRunner("no:SavedNet:80:WPA2\nno:OpenNet:60:--\n", savedWiFi{uuid: "u-saved", ssid: "SavedNet"})
	savedPicker := &fakePicker{pickID: "ssid:SavedNet"}
	if _, err := menu.NewService(menu.Deps{Runner: savedRunner, Picker: savedPicker}).RunWiFiMenu(context.Background()); err != nil {
		t.Fatalf("saved connect: %v", err)
	}
	if savedPicker.secretCalled {
		t.Error("saved network must not prompt for password")
	}
	if last := savedRunner.calls[len(savedRunner.calls)-1]; !slices.Equal(last.args, []string{"connection", "up", "uuid", "u-saved"}) {
		t.Errorf("saved connect args = %v, want connection up uuid u-saved", last.args)
	}

	openPicker := &fakePicker{pickID: "ssid:OpenNet"}
	if _, err := menu.NewService(menu.Deps{Runner: savedRunner, Picker: openPicker}).RunWiFiMenu(context.Background()); err != nil {
		t.Fatalf("open connect: %v", err)
	}
	if openPicker.secretCalled {
		t.Error("open network must not prompt for password")
	}
	if last := savedRunner.calls[len(savedRunner.calls)-1]; !slices.Equal(last.args, []string{"device", "wifi", "connect", "OpenNet"}) {
		t.Errorf("open connect args = %v", last.args)
	}
}

// savedWiFi is a NetworkManager profile of the fake nmcli.
type savedWiFi struct {
	uuid, ssid string
	lastUsed   int
	active     bool
}

func newFakeWiFiRunner(listOut string, saved ...savedWiFi) *fakeRunner {
	profiles, details := "u-eth:802-3-ethernet:9999999999:yes\n", ""
	for _, p := range saved {
		active := "no"
		if p.active {
			active = "yes"
		}
		profiles += fmt.Sprintf("%s:802-11-wireless:%d:%s\n", p.uuid, p.lastUsed, active)
		// One property a line, where nmcli escapes nothing.
		details += "connection.uuid:" + p.uuid + "\n802-11-wireless.ssid:" + p.ssid + "\n"
	}
	return &fakeRunner{
		bins: map[string]bool{"nmcli": true},
		handler: func(_ string, args []string, _ []byte) ([]byte, []byte, error) {
			line := strings.Join(args, " ")
			if strings.HasPrefix(line, "-t -f connection.uuid,802-11-wireless.ssid connection show uuid u-") && !slices.Contains(args, "u-eth") {
				return []byte(details), nil, nil
			}
			switch line {
			case "-t -f WIFI g":
				return []byte("enabled\n"), nil, nil
			case "-t -f UUID,TYPE,TIMESTAMP,ACTIVE connection show":
				return []byte(profiles), nil, nil
			case "-t -f ACTIVE,SSID,SIGNAL,SECURITY device wifi list":
				return []byte(listOut), nil, nil
			default:
				return nil, nil, nil
			}
		},
	}
}

func assertRunnerCommands(t *testing.T, calls []runCall, want []string) {
	t.Helper()
	if len(calls) != len(want) {
		t.Fatalf("runner calls = %d, want %d: %+v", len(calls), len(want), calls)
	}
	for i, w := range want {
		got := strings.TrimSpace(calls[i].name + " " + strings.Join(calls[i].args, " "))
		if got != w {
			t.Errorf("call[%d] = %q, want %q", i, got, w)
		}
	}
}

func assertWiFiNetwork(t *testing.T, got menu.WiFiNetwork, ssid string, active bool, signal int, saved, secured bool) {
	t.Helper()
	if got.SSID != ssid || got.Active != active || got.Signal != signal || got.Saved != saved || got.Secured != secured {
		t.Errorf("network = %+v, want ssid=%q active=%t signal=%d saved=%t secured=%t", got, ssid, active, signal, saved, secured)
	}
}

// NetworkManager names a profile after its network only by default: "Home 1"
// after the network was added again, anything at all once renamed. With two
// profiles for a network, the active one is meant, else the last one used.
func TestWiFiFindsProfilesByNetworkNotByName(t *testing.T) {
	t.Parallel()
	saved := []savedWiFi{
		{uuid: "u-old", ssid: "Home:5\\G", lastUsed: 100},
		{uuid: "u-new", ssid: "Home:5\\G", lastUsed: 2000},
		{uuid: "u-busy", ssid: "Office", lastUsed: 5, active: true},
		{uuid: "u-idle", ssid: "Office", lastUsed: 900},
	}
	runner := newFakeWiFiRunner("yes:Office:70:WPA2\nno:Home\\:5\\\\G:60:WPA2\n", saved...)
	svc := menu.NewService(menu.Deps{Runner: runner})
	state, err := svc.WiFiStatus(context.Background())
	if err != nil || len(state.Networks) != 2 || !state.Networks[0].Saved || !state.Networks[1].Saved {
		t.Fatalf("status = %+v, %v; want both networks saved", state, err)
	}
	if err := svc.ConnectSavedWiFi(context.Background(), "Home:5\\G"); err != nil {
		t.Fatal(err)
	}
	if last := runner.calls[len(runner.calls)-1]; !slices.Equal(last.args, []string{"connection", "up", "uuid", "u-new"}) {
		t.Errorf("connect args = %v, want the profile used last", last.args)
	}
	if err := svc.DisconnectWiFi(context.Background(), "Office"); err != nil {
		t.Fatal(err)
	}
	if last := runner.calls[len(runner.calls)-1]; !slices.Equal(last.args, []string{"connection", "down", "uuid", "u-busy"}) {
		t.Errorf("disconnect args = %v, want the active profile", last.args)
	}
	if err := svc.ConnectSavedWiFi(context.Background(), "Cafe"); !errors.Is(err, menu.ErrInvalidEntry) {
		t.Errorf("connect without a profile = %v, want ErrInvalidEntry", err)
	}
}

// nmcli leaves without a word when it asks for the password again; the
// error must say what that means, and never what the password was.
func TestWiFiWrongPasswordIsNamedAndForgotten(t *testing.T) {
	t.Parallel()
	inner := newFakeWiFiRunner("no:Cafe:60:WPA2\n", savedWiFi{uuid: "u-cafe", ssid: "Cafe"})
	saved := inner.handler
	inner.handler = func(name string, args []string, stdin []byte) ([]byte, []byte, error) {
		if args[0] == "--ask" {
			return nil, nil, menu.ErrPasswordRefused
		}
		return saved(name, args, stdin)
	}
	err := menu.NewService(menu.Deps{Runner: inner}).ConnectWiFi(context.Background(), "Cafe", "s3cr3t")
	if !errors.Is(err, menu.ErrPasswordRefused) || strings.Contains(err.Error(), "s3cr3t") {
		t.Errorf("err = %v, want ErrPasswordRefused without the password", err)
	}
	// Left in place, the profile would make the menu skip the password prompt.
	want := []string{"connection", "delete", "uuid", "u-cafe"}
	if last := inner.calls[len(inner.calls)-1]; !slices.Equal(last.args, want) {
		t.Errorf("last call = %v, want %v", last.args, want)
	}
}
