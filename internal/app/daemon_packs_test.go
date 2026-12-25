package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/app"
	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/platform/ipc"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
)

type packReply struct {
	Name   string         `json:"name"`
	Action string         `json:"action"`
	Plan   string         `json:"plan"`
	Report map[string]any `json:"report"`
}

// packsDaemon is a kaikid whose home has the packs one and two applied. The
// user has edited o.lua of the first.
func packsDaemon(t *testing.T) (client *ipc.Client, home, hypr string) {
	t.Helper()
	client, cfgDir := settingsDaemon(t)
	home = filepath.Dir(filepath.Dir(cfgDir))
	t.Setenv("HOME", home)
	hypr = filepath.Join(filepath.Dir(cfgDir), "hypr")
	runKaiki(t, "pack", "apply", "--yes", appPack(t, "one", map[string]string{
		"wm/hypr/user.d/o.lua": "-- one\n",
		"wm/hypr/user.d/p.lua": "-- two\n",
		"wm/hypr/user.lua":     "-- main\n",
	}))
	runKaiki(t, "pack", "apply", "--yes", appPack(t, "two", map[string]string{"wm/hypr/user.d/t.lua": "-- t\n"}))
	mustWriteAppFile(t, filepath.Join(hypr, "user.d", "o.lua"), "-- mine\n")
	return client, home, hypr
}

func runKaiki(t *testing.T, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), args, &out, &stderr); code != 0 {
		t.Fatalf("%v: code=%d stderr=%q", args, code, stderr.String())
	}
	return out.String()
}

func planPack(t *testing.T, client *ipc.Client, action string) packReply {
	t.Helper()
	var plan packReply
	mustCall(t, client, protocol.MethodPacksPlan, map[string]string{"name": "one", "action": action}, &plan)
	if plan.Name != "one" || plan.Action != action || plan.Plan == "" {
		t.Fatalf("plan = %+v", plan)
	}
	return plan
}

func runPlan(client *ipc.Client, plan packReply, dst any) error {
	return client.Call(context.Background(), protocol.MethodPacksRun, map[string]string{"name": plan.Name, "action": plan.Action, "plan": plan.Plan}, dst)
}

func TestPacksOverTheSocketMatchTheCLI(t *testing.T) {
	client, home, _ := packsDaemon(t)
	short := func(raw string) string { return strings.ReplaceAll(raw, home+"/", "~/") }

	var got struct {
		Packs []deploy.InstalledPack `json:"packs"`
	}
	mustCall(t, client, protocol.MethodPacksGet, nil, &got)
	var want []deploy.InstalledPack
	if err := json.Unmarshal([]byte(short(runKaiki(t, "pack", "--json", "list"))), &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != 2 || !reflect.DeepEqual(got.Packs, want) {
		t.Errorf("packs = %+v, want %+v", got.Packs, want)
	}
	compare := func(action string) {
		t.Helper()
		var want map[string]any
		if err := json.Unmarshal([]byte(short(runKaiki(t, "pack", "--json", action, "--dry-run", "one"))), &want); err != nil {
			t.Fatal(err)
		}
		plan := planPack(t, client, action)
		if !reflect.DeepEqual(plan.Report, want) {
			t.Errorf("%s: report = %v\nwant %v", action, plan.Report, want)
		}
		if raw, _ := json.Marshal(plan); strings.Contains(string(raw), home) || !strings.Contains(string(raw), "~/") {
			t.Errorf("%s: paths are not short: %s", action, raw)
		}
		if again := planPack(t, client, action); again.Plan != plan.Plan {
			t.Errorf("%s: the same plan has the hashes %s and %s", action, plan.Plan, again.Plan)
		}
	}
	compare("disable")
	compare("remove")
	runKaiki(t, "pack", "disable", "--yes", "one")
	compare("enable")
}

func TestPacksRunKeepsAnEdit(t *testing.T) {
	client, home, hypr := packsDaemon(t)
	sub := subscribeOnOwnConn(t, filepath.Join(home, "config", "kaiki"), protocol.TopicPacks)
	lua := filepath.Join(hypr, "user.d", "o.lua")

	var done packReply
	if err := runPlan(client, planPack(t, client, "disable"), &done); err != nil {
		t.Fatal(err)
	}
	assertNextEvent(t, sub, protocol.TopicPacks, "changed")
	if raw, err := os.ReadFile(lua + ".off"); err != nil || string(raw) != "-- mine\n" { //nolint:gosec // G304: the test's own file.
		t.Errorf("after the switch: %q, %v", raw, err)
	}
	if done.Report["snapshot_id"] == nil || done.Report["enabled"] != false {
		t.Errorf("report = %v", done.Report)
	}
	if err := runPlan(client, planPack(t, client, "remove"), &done); err != nil {
		t.Fatal(err)
	}
	assertNextEvent(t, sub, protocol.TopicPacks, "changed")
	saved, _ := done.Report["saved"].([]any)
	if len(saved) != 1 {
		t.Fatalf("saved = %v", done.Report)
	}
	first, _ := saved[0].(map[string]any)
	at, _ := first["saved_as"].(string)
	if raw, err := os.ReadFile(strings.Replace(at, "~", home, 1)); err != nil || string(raw) != "-- mine\n" {
		t.Errorf("the saved edit: %q, %v", raw, err)
	}
}

func TestPacksRunRefusesAnotherPlan(t *testing.T) {
	client, _, hypr := packsDaemon(t)
	lua := filepath.Join(hypr, "user.d", "o.lua")
	plan := planPack(t, client, "remove")
	mustWriteAppFile(t, lua, "-- one\n") // no edit to save any more
	assertRPCErrorCode(t, runPlan(client, plan, nil), protocol.CodePlanChanged)

	other := planPack(t, client, "disable")
	other.Action = "remove"
	assertRPCErrorCode(t, runPlan(client, other, nil), protocol.CodePlanChanged)
	other.Plan = ""
	assertRPCErrorCode(t, runPlan(client, other, nil), protocol.CodeInvalidParams)
	if _, err := os.Stat(lua); err != nil {
		t.Errorf("a refused run changed something: %v", err)
	}

	// Two windows with the same plan: one works, the other is told.
	plan = planPack(t, client, "disable")
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range errs {
		conn := dialTestDaemon(t, filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "kaiki.sock"))
		defer func() { _ = conn.Close() }()
		wg.Go(func() { errs[i] = runPlan(conn, plan, nil) })
	}
	wg.Wait()
	if i := slices.Index(errs, nil); i < 0 {
		t.Errorf("both runs were refused: %v", errs)
	} else {
		assertRPCErrorCode(t, errs[1-i], protocol.CodePlanChanged)
	}
}

func TestPacksTakeOnlyNamesOfRecordedPacks(t *testing.T) {
	client, _, _ := packsDaemon(t)
	for _, method := range []string{protocol.MethodPacksPlan, protocol.MethodPacksRun} {
		for name, code := range map[string]int{"nope": protocol.CodeNotFound, "../packs/one": protocol.CodeNotFound, "/etc": protocol.CodeNotFound, "": protocol.CodeInvalidParams} {
			err := client.Call(context.Background(), method, map[string]string{"name": name, "action": "remove", "plan": "x"}, nil)
			assertRPCErrorCode(t, err, code)
		}
		err := client.Call(context.Background(), method, map[string]string{"name": "one", "action": "apply", "plan": "x"}, nil)
		assertRPCErrorCode(t, err, protocol.CodeInvalidParams)
	}
}

// Another kaiki command holds the lock: the run waits for it, the rest of
// kaikid does not, and a client that has gone does not cut the run short.
func TestPacksRunWaitsAlone(t *testing.T) {
	client, home, hypr := packsDaemon(t)
	sub := subscribeOnOwnConn(t, filepath.Join(home, "config", "kaiki"), protocol.TopicPacks)
	plan := planPack(t, client, "disable")
	lock, err := os.Open(filepath.Join(os.Getenv("XDG_DATA_HOME"), "kaiki", "deploy")) //nolint:gosec // G703: the test's own directory.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	gone := dialTestDaemon(t, filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "kaiki.sock"))
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	// The deadline of the socket may pass a moment before that of the context.
	if err := gone.Call(ctx, protocol.MethodPacksRun, plan, nil); !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the run did not wait: %v", err)
	}
	_ = gone.Close()

	quick, stop := context.WithTimeout(context.Background(), time.Second)
	defer stop()
	for _, method := range []string{protocol.MethodPing, protocol.MethodPacksGet, protocol.MethodThemeCurrent} {
		if err := client.Call(quick, method, nil, nil); err != nil {
			t.Errorf("%s while a run waits: %v", method, err)
		}
	}
	if _, err := os.Stat(filepath.Join(hypr, "user.d", "o.lua")); err != nil {
		t.Errorf("the run did not wait: %v", err)
	}
	_ = lock.Close()
	assertNextEvent(t, sub, protocol.TopicPacks, "changed")
	if _, err := os.Stat(filepath.Join(hypr, "user.d", "o.lua.off")); err != nil {
		t.Errorf("the run was dropped with its client: %v", err)
	}
}

func TestPacksRunThatFailsSaysWhatHappened(t *testing.T) {
	client, _, hypr := packsDaemon(t)
	plan := planPack(t, client, "disable")
	dir := filepath.Join(hypr, "user.d")
	if err := os.Chmod(dir, 0o500); err != nil { //nolint:gosec // G302: a directory.
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o700) }() //nolint:gosec // G302: a directory.
	err := runPlan(client, plan, nil)
	assertRPCErrorCode(t, err, protocol.CodeInternalError)
	var rpcErr *protocol.RPCError
	var data packReply
	if !errors.As(err, &rpcErr) || json.Unmarshal(rpcErr.Data, &data) != nil || data.Report["snapshot_id"] == nil {
		t.Fatalf("err = %v, data %+v", err, data)
	}
	if strings.Contains(rpcErr.Message, dir) {
		t.Errorf("message = %q", rpcErr.Message)
	}
	var got struct {
		Packs []deploy.InstalledPack `json:"packs"`
	}
	mustCall(t, client, protocol.MethodPacksGet, nil, &got)
	if got.Packs[0].Status != "disabling" {
		t.Errorf("status = %q", got.Packs[0].Status)
	}
}

// The binds of a pack that is switched off must go at once, so Hyprland is told
// by kaikid as it is by the command.
func TestPacksRunReloadsHyprland(t *testing.T) {
	client, _, hypr := packsDaemon(t)
	mustWriteAppFile(t, filepath.Join(hypr, "hyprland.lua"), "-- main\n")
	dir := filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "hypr", "sig")
	if err := os.MkdirAll(dir, 0o700); err != nil { //nolint:gosec // G703: the test's own directory.
		t.Fatal(err)
	}
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", filepath.Join(dir, ".socket.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	asked := make(chan string, 16)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 256)
			n, _ := conn.Read(buf)
			asked <- string(buf[:n])
			_, _ = io.WriteString(conn, "ok")
			_ = conn.Close()
		}
	}()
	t.Setenv("HYPRLAND_INSTANCE_SIGNATURE", "sig")
	if err := runPlan(client, planPack(t, client, "disable"), nil); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-asked:
		if !strings.Contains(got, "reload") {
			t.Errorf("Hyprland was asked %q", got)
		}
	default:
		t.Error("Hyprland was not told to reload")
	}
}
