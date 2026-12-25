package deploy_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

func packReceipts(cfg string) receipt.Store {
	return receipt.Store{Dir: filepath.Join(filepath.Dir(cfg), ".local", "state", "kaiki", "packs")}
}

func mustReceipt(t *testing.T, cfg, name string) receipt.Receipt {
	t.Helper()
	r, found, err := packReceipts(cfg).Load(name)
	if err != nil || !found {
		t.Fatalf("receipt of %s: found=%v err=%v", name, found, err)
	}
	return r
}

func assertNoReceipt(t *testing.T, cfg, name string) {
	t.Helper()
	assertMissing(t, filepath.Join(packReceipts(cfg).Dir, name+".json"))
}

func ownedPaths(r receipt.Receipt) []string {
	var out []string
	for _, f := range r.Files {
		out = append(out, f.Path)
	}
	return out
}

// priorOf returns the saved copy of what the pack replaced at path, "" when
// the receipt names none.
func priorOf(t *testing.T, cfg string, r receipt.Receipt, path string) string {
	t.Helper()
	for _, f := range r.Files {
		if f.Path == path && f.Prior != nil {
			return readStr(t, packReceipts(cfg).PriorPath(r.Name, *f.Prior))
		}
	}
	return ""
}

func rollback(t *testing.T, svc *deploy.Service, id string) deploy.RollbackReport {
	t.Helper()
	rep, err := svc.Rollback(t.Context(), deploy.RollbackOptions{SnapshotID: id})
	if err != nil {
		t.Fatalf("Rollback(%q): %v", id, err)
	}
	return rep
}

func actionDetail(rep deploy.RollbackReport, path string) string {
	for _, a := range rep.Actions {
		if a.Path == path {
			return a.Status + ": " + a.Detail
		}
	}
	return ""
}

func TestPackReceiptRecordsWhatWasInstalled(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, userLua, "-- mine\n")
	mustWriteFile(t, filepath.Join(cfg, "fcitx5", "profile"), "[mine]\n")
	mustWriteFile(t, filepath.Join(cfg, "kaiki", "pkg_user.lst"), "htop\n")
	pack := v2Pack(t, "kaiki-jp", map[string]string{
		"wm/hypr/user.lua":         "-- pack\n",
		"wm/hypr/user.d/jp.lua":    "hello",
		"config/fcitx5/profile":    "[pack]\n",
		"packages/pkg_user.lst":    "tesseract\n",
		"packages/pkg_aur.lst":     "mcomix\n",
		"plugins/demo/plugin.json": `{"api":1,"name":"Demo","bar":[{"id":"b","icon":"x","run":["true"]}]}`,
	})
	mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "kaiki-jp", "pack_version": "0.1.2"}`)

	plan := applyPack(t, svc, deploy.PackOptions{Path: pack, DryRun: true})
	if plan.PackID != "kaiki-jp" {
		t.Errorf("plan pack_id = %q", plan.PackID)
	}
	assertMissing(t, packReceipts(cfg).Dir)

	applyPack(t, svc, deploy.PackOptions{Path: pack})
	r := mustReceipt(t, cfg, "kaiki-jp")
	if r.Status != "installed" || !r.Enabled || r.PackVersion != "0.1.2" || r.Source != pack || r.Format != 1 {
		t.Errorf("receipt = %+v", r)
	}
	jpLua := filepath.Join(cfg, "hypr", "user.d", "jp.lua")
	// Package lists and the bar file are shared with the user and other packs.
	want := []string{jpLua, userLua, filepath.Join(cfg, "kaiki", "plugins", "demo", "plugin.json")}
	if got := ownedPaths(r); !slices.Equal(got, want) {
		t.Errorf("owned = %v, want %v", got, want)
	}
	if f := r.Files[0]; f.Module != "wm" || f.SHA256 != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" || f.Prior != nil {
		t.Errorf("jp.lua entry = %+v", f)
	}
	if got := priorOf(t, cfg, r, userLua); got != "-- mine\n" {
		t.Errorf("prior of user.lua = %q, want the user's file", got)
	}
	if !slices.Contains(r.CreatedDirs, filepath.Dir(jpLua)) || slices.Contains(r.CreatedDirs, filepath.Join(cfg, "hypr")) {
		t.Errorf("created_dirs = %v", r.CreatedDirs)
	}
	if !slices.Equal(r.ConfigSkipped, []string{"fcitx5"}) {
		t.Errorf("config_skipped = %v", r.ConfigSkipped)
	}
}

// A write that fails leaves a receipt that says so; applying again finishes it
// and does not mistake the first attempt's files for the user's.
func TestPackInterruptedApplyIsFinishedByApplyingAgain(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	mustWriteFile(t, userLua, "-- mine\n")
	// waybar/ is a link to nowhere, so the last file cannot be written.
	waybar := filepath.Join(cfg, "waybar")
	if err := os.Symlink(filepath.Join(cfg, "gone", "waybar"), waybar); err != nil {
		t.Fatal(err)
	}
	pack := v2Pack(t, "p", map[string]string{"wm/hypr/user.lua": "-- pack\n", "wm/waybar/style.css": "/* pack */\n"})
	if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: pack}); err == nil || !strings.Contains(err.Error(), "apply it again") {
		t.Fatalf("err = %v, want a failed apply that says how to finish it", err)
	}
	if r := mustReceipt(t, cfg, "p"); r.Status != "pending" || len(r.Files) != 2 {
		t.Errorf("receipt after the failure = %+v, want pending with both files", r)
	}

	if err := os.Remove(waybar); err != nil {
		t.Fatal(err)
	}
	applyPack(t, svc, deploy.PackOptions{Path: pack})
	r := mustReceipt(t, cfg, "p")
	if r.Status != "installed" || priorOf(t, cfg, r, userLua) != "-- mine\n" {
		t.Errorf("receipt = %+v, want installed with the user's file as prior", r)
	}

	// Undone one by one: first the second attempt, back to the honest
	// "pending", then the first.
	rollback(t, svc, "")
	if r := mustReceipt(t, cfg, "p"); r.Status != "pending" {
		t.Errorf("status after undoing the second attempt = %q, want pending", r.Status)
	}
	rollback(t, svc, "")
	assertNoReceipt(t, cfg, "p")
	if got := readStr(t, userLua); got != "-- mine\n" {
		t.Errorf("user.lua = %q", got)
	}
	assertMissing(t, packReceipts(cfg).Dir)
}

func TestPackRefusesAPathAnotherPackOwns(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	style := filepath.Join(cfg, "waybar", "style.css")
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "first", map[string]string{"wm/waybar/style.css": "/* 1 */\n", "wm/anim.json": "{}\n"})})
	second := v2Pack(t, "second", map[string]string{"wm/waybar/style.css": "/* 2 */\n", "wm/overlay.json": "{}\n"})

	for _, dry := range []bool{true, false} {
		_, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: second, DryRun: dry})
		if !errors.Is(err, deploy.ErrPathOwned) || !strings.Contains(err.Error(), style+" (first)") || !strings.Contains(err.Error(), "--take-over") {
			t.Errorf("dry-run=%v: err = %v, want ErrPathOwned naming the pack and the file", dry, err)
		}
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "overlay.json"))
	assertNoReceipt(t, cfg, "second")

	plan := applyPack(t, svc, deploy.PackOptions{Path: second, DryRun: true, TakeOver: true})
	want := []deploy.TakenPath{{Path: style, Pack: "first"}}
	if !slices.Equal(plan.TakenOver, want) || len(mustReceipt(t, cfg, "first").Files) != 2 {
		t.Errorf("plan taken_over = %v, want %v and nothing changed", plan.TakenOver, want)
	}

	rep := applyPack(t, svc, deploy.PackOptions{Path: second, TakeOver: true})
	if !slices.Equal(rep.TakenOver, want) {
		t.Errorf("taken_over = %v", rep.TakenOver)
	}
	if got := ownedPaths(mustReceipt(t, cfg, "first")); slices.Contains(got, style) || len(got) != 1 {
		t.Errorf("first still owns %v", got)
	}
	if got := priorOf(t, cfg, mustReceipt(t, cfg, "second"), style); got != "/* 1 */\n" {
		t.Errorf("prior = %q, want the first pack's file", got)
	}

	// Undoing the take-over gives the path back to its first owner.
	rollback(t, svc, "")
	if got := readStr(t, style); got != "/* 1 */\n" {
		t.Errorf("style.css = %q", got)
	}
	if got := ownedPaths(mustReceipt(t, cfg, "first")); !slices.Contains(got, style) {
		t.Errorf("first owns %v, want style.css back", got)
	}
	assertNoReceipt(t, cfg, "second")
}

// Package lists are merged, so two packs may both add to them.
func TestPacksSharePackageLists(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	for _, name := range []string{"one", "two"} {
		pack := v2Pack(t, name, map[string]string{"packages/pkg_user.lst": name + "\n"})
		mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2, "name": "`+name+`", "modules": {"packages": {"strategy": "replace"}}}`)
		applyPack(t, svc, deploy.PackOptions{Path: pack})
		if r := mustReceipt(t, cfg, name); len(r.Files) != 0 {
			t.Errorf("%s owns %v, want nothing", name, ownedPaths(r))
		}
	}
}

func TestPackReapplyKeepsTheFirstPrior(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	added := filepath.Join(cfg, "hypr", "user.d", "p.lua")
	mustWriteFile(t, userLua, "-- mine\n")
	for _, body := range []string{"-- v1\n", "-- v1\n", "-- v2\n", "-- v3\n"} {
		applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.lua": body, "wm/hypr/user.d/p.lua": body})})
		r := mustReceipt(t, cfg, "p")
		if got := priorOf(t, cfg, r, userLua); got != "-- mine\n" {
			t.Errorf("after %q prior = %q, want the user's file", body, got)
		}
		if got := priorOf(t, cfg, r, added); got != "" {
			t.Errorf("after %q a file the pack created has the prior %q", body, got)
		}
	}
	// A run that writes less still leaves the pack the owner of what is on disk.
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"themes/p.json": "{}\n"}), Modules: []string{deploy.PackModuleThemes}})
	if r := mustReceipt(t, cfg, "p"); len(r.Files) != 3 || priorOf(t, cfg, r, userLua) != "-- mine\n" {
		t.Errorf("receipt = %+v, want the files of both runs", r)
	}
}

// installWithoutReceipt applies a pack and deletes the record, which is what an
// install made by an older KaikiDE looks like.
func installWithoutReceipt(t *testing.T, svc *deploy.Service, cfg, pack string) string {
	t.Helper()
	rep := applyPack(t, svc, deploy.PackOptions{Path: pack})
	if err := os.RemoveAll(packReceipts(cfg).Dir); err != nil {
		t.Fatal(err)
	}
	return rep.SnapshotID
}

func TestPackAdoptsAnInstallWithoutReceipt(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	jpLua := filepath.Join(cfg, "hypr", "user.d", "jp.lua")
	anim := filepath.Join(cfg, "kaiki", "anim.json")
	profile := filepath.Join(cfg, "fcitx5", "profile")
	pack := v2Pack(t, "kaiki-jp", map[string]string{
		"wm/hypr/user.d/jp.lua": "-- jp\n", "wm/anim.json": "{}\n",
		"config/fcitx5/profile": "[pack]\n", "config/fcitx5/config": "[pack]\n",
	})
	installWithoutReceipt(t, svc, cfg, pack)
	mustWriteFile(t, anim, `{"mine": true}`)
	mustWriteFile(t, profile, "[mine]\n")

	applyPack(t, svc, deploy.PackOptions{Path: pack})
	r := mustReceipt(t, cfg, "kaiki-jp")
	// fcitx5 is one unit: with an edited file in it none of it is the pack's.
	if got := ownedPaths(r); !slices.Equal(got, []string{jpLua, anim}) || !slices.Equal(r.ConfigSkipped, []string{"fcitx5"}) {
		t.Errorf("owned = %v skipped = %v", got, r.ConfigSkipped)
	}
	if got := readStr(t, profile); got != "[mine]\n" {
		t.Errorf("profile = %q, want the user's edit", got)
	}
	if got := priorOf(t, cfg, r, jpLua); got != "" {
		t.Errorf("an identical file has the prior %q", got)
	}
	if got := priorOf(t, cfg, r, anim); got != `{"mine": true}` {
		t.Errorf("prior of the edited file = %q, want the edit", got)
	}

	rollback(t, svc, "")
	assertNoReceipt(t, cfg, "kaiki-jp")
	if got := readStr(t, jpLua) + readStr(t, anim); got != "-- jp\n"+`{"mine": true}` {
		t.Errorf("files after undoing the adoption = %q", got)
	}
}

// When a newer version of the pack adopts the install, what it replaces is the
// pack's own older file. Recording that as prior would bring the old binds back
// on removal, so the snapshots are asked what was there before the pack.
func TestPackAdoptionLooksPastThePacksOwnOlderFile(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	added := filepath.Join(cfg, "hypr", "user.d", "p.lua")
	mustWriteFile(t, userLua, "-- mine\n")
	id := installWithoutReceipt(t, svc, cfg, v2Pack(t, "p", map[string]string{"wm/hypr/user.lua": "-- v1\n", "wm/hypr/user.d/p.lua": "-- v1\n"}))
	if err := svc.RecordWritten(id); err != nil {
		t.Fatal(err)
	}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.lua": "-- v2\n", "wm/hypr/user.d/p.lua": "-- v2\n"})})
	r := mustReceipt(t, cfg, "p")
	if got := priorOf(t, cfg, r, userLua); got != "-- mine\n" {
		t.Errorf("prior of user.lua = %q, want the user's file from before the pack", got)
	}
	if got := priorOf(t, cfg, r, added); got != "" {
		t.Errorf("prior of p.lua = %q, want none", got)
	}
}

func TestPackCorruptReceiptIsReportedAndKept(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	path := filepath.Join(packReceipts(cfg).Dir, "p.json")
	mustWriteFile(t, path, "{broken")
	own := v2Pack(t, "p", map[string]string{"wm/anim.json": "{}\n"})
	for _, dry := range []bool{true, false} {
		if _, err := svc.ApplyPack(t.Context(), deploy.PackOptions{Path: own, DryRun: dry}); !errors.Is(err, receipt.ErrUnreadable) || !strings.Contains(err.Error(), path) {
			t.Errorf("dry-run=%v: err = %v, want ErrUnreadable naming the file", dry, err)
		}
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "anim.json"))

	// Another pack still applies, and the plan says what could not be checked.
	rep := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "q", map[string]string{"wm/anim.json": "{}\n"})})
	if len(rep.Notes) != 1 || !strings.Contains(rep.Notes[0], path) {
		t.Errorf("notes = %q, want one naming %s", rep.Notes, path)
	}
	packs, err := svc.InstalledPacks()
	if err != nil || len(packs) != 2 || packs[0].Name != "p" || packs[0].Error == "" || packs[1].Name != "q" || packs[1].Files != 1 {
		t.Errorf("InstalledPacks = (%+v, %v)", packs, err)
	}
	// Nor does undoing a run of the pack replace a receipt damaged since.
	other := packReceipts(cfg).Path("q")
	mustWriteFile(t, other, "{broken too")
	if got := actionDetail(rollback(t, svc, ""), other); !strings.HasPrefix(got, "skipped: ") || readStr(t, other) != "{broken too" {
		t.Errorf("rollback reported %q and left %q", got, readStr(t, other))
	}
	assertMissing(t, filepath.Join(cfg, "kaiki", "anim.json"))
	if got := readStr(t, path); got != "{broken" {
		t.Errorf("the corrupt receipt became %q", got)
	}
}

// The name of a pack comes from whoever wrote it and becomes a file name here.
func TestPackNameThatIsNoFileNameFallsBackToTheFolder(t *testing.T) {
	t.Parallel()
	for manifest, folder := range map[string]string{
		`{"version": 2, "name": "../../evil"}`: "My Rice",
		`{"version": 2}`:                       "my-rice",
		`{"version": 1, "name": "日本"}`:         "my.rice",
	} {
		svc, cfg := packV2Home(t)
		pack := v2Pack(t, folder, map[string]string{"wm/anim.json": "{}\n"})
		mustWriteFile(t, filepath.Join(pack, "pack.json"), manifest)
		rep := applyPack(t, svc, deploy.PackOptions{Path: pack})
		if rep.PackID != "my-rice" || !slices.ContainsFunc(rep.Notes, func(n string) bool { return strings.Contains(n, `"my-rice"`) }) {
			t.Errorf("%s in %q: pack_id = %q notes = %q", manifest, folder, rep.PackID, rep.Notes)
		}
		mustReceipt(t, cfg, "my-rice")
	}
}

// A pack cloned from git sits in a temporary folder whose name changes on each
// run, and its URL may carry a token.
func TestPackFromAURLIsNamedAfterTheRepository(t *testing.T) {
	t.Parallel()
	for url, source := range map[string]string{
		"https://me@example.org/me/My-Rice.git": "https://example.org/me/My-Rice.git",
		"git@example.org:my-rice.git":           "git@example.org:my-rice.git",
		"file:///srv/my-rice/":                  "file:///srv/my-rice/",
	} {
		svc, cfg := packV2Home(t)
		pack := v2Pack(t, "kaiki-clone-123", map[string]string{"wm/anim.json": "{}\n"})
		mustWriteFile(t, filepath.Join(pack, "pack.json"), `{"version": 2}`)
		applyPack(t, svc, deploy.PackOptions{Path: pack, Source: url})
		if r := mustReceipt(t, cfg, "my-rice"); r.Source != source {
			t.Errorf("source = %q, want %q", r.Source, source)
		}
	}
}

// People link configs out of a dotfiles checkout. The pack writes through the
// link, and undoing it restores the target and leaves the link a link.
func TestPackReceiptWithSymlinkedFiles(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	userLua := filepath.Join(cfg, "hypr", "user.lua")
	target := filepath.Join(filepath.Dir(cfg), "dotfiles", "user.lua")
	mustWriteFile(t, target, "-- mine\n")
	mustWriteFile(t, filepath.Join(cfg, "hypr", "x"), "")
	if err := os.Symlink(target, userLua); err != nil {
		t.Fatal(err)
	}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.lua": "-- pack\n", "wm/hypr/user.d/p.lua": "-- pack\n"})})
	if got := priorOf(t, cfg, mustReceipt(t, cfg, "p"), userLua); got != "-- mine\n" {
		t.Errorf("prior = %q", got)
	}
	// The user moves the pack's file into the checkout and links it back.
	lua := filepath.Join(cfg, "hypr", "user.d", "p.lua")
	moved := filepath.Join(filepath.Dir(target), "p.lua")
	if err := errors.Join(os.Rename(lua, moved), os.Symlink(moved, lua)); err != nil {
		t.Fatal(err)
	}
	rep := rollback(t, svc, "")
	if got := actionDetail(rep, lua); got != "skipped: a link of yours" {
		t.Errorf("report line = %q", got)
	}
	info, err := os.Lstat(userLua)
	if err != nil || info.Mode()&os.ModeSymlink == 0 || readStr(t, target) != "-- mine\n" {
		t.Errorf("user.lua = %v (%v), target = %q", info, err, readStr(t, target))
	}
}

func TestSnapshotNamesTheOwnerInItsManifest(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	rep := applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/anim.json": "{}\n"})})
	raw := readStr(t, filepath.Join(filepath.Dir(cfg), ".local", "share", "kaiki", "deploy", "backups", rep.SnapshotID, "manifest.json"))
	var m deploy.SnapshotManifest
	if err := json.Unmarshal([]byte(raw), &m); err != nil || len(m.Files) != 2 {
		t.Fatalf("manifest = %s (%v)", raw, err)
	}
	if m.Files[0].Pack != "p" || m.Files[0].Receipt || m.Files[0].WrittenSHA256 == "" || !m.Files[1].Receipt {
		t.Errorf("files = %+v", m.Files)
	}
}

// Snapshots from before written hashes cannot say whose a file is; in user.d
// the write ledger still can.
func TestPackAdoptionWithSnapshotsWithoutHashes(t *testing.T) {
	t.Parallel()
	svc, cfg := packV2Home(t)
	lua := filepath.Join(cfg, "hypr", "user.d", "p.lua")
	installWithoutReceipt(t, svc, cfg, v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": "-- v1\n"}))
	if err := os.RemoveAll(filepath.Join(filepath.Dir(cfg), ".local", "share", "kaiki", "deploy")); err != nil {
		t.Fatal(err)
	}
	applyPack(t, svc, deploy.PackOptions{Path: v2Pack(t, "p", map[string]string{"wm/hypr/user.d/p.lua": "-- v2\n"})})
	if got := priorOf(t, cfg, mustReceipt(t, cfg, "p"), lua); got != "" {
		t.Errorf("prior = %q, want none: it is the pack's own older file", got)
	}
}
