package deploy_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
	"github.com/LapisuZXC/KaikiDE/internal/receipt"
)

// This file has the user of the random sequences, and the checks that hold after
// every step whatever the step was.

const pluginWrap = `{"api": 1, "name": "ps", "description": "%s"}`

// wrap puts body into a form that the file at path may have.
func wrap(path, body string) string {
	if filepath.Base(path) == "plugin.json" {
		return fmt.Sprintf(pluginWrap, body)
	}
	return body
}

func unwrap(raw string) string {
	var manifest struct{ Description string }
	if strings.HasPrefix(raw, `{"api"`) && json.Unmarshal([]byte(raw), &manifest) == nil {
		return manifest.Description
	}
	return raw
}

// write is the user writing a file anew.
func (r *orderRun) write(path string) {
	r.t.Helper()
	r.giveUp(path)
	body := fmt.Sprintf("edit %d", r.rng.IntN(1_000_000))
	r.ever[body] = true
	mustWriteFile(r.t, path, wrap(path, body))
}

// giveUp forgets the edit in the file, which the user replaces themselves.
func (r *orderRun) giveUp(path string) {
	if raw, err := os.ReadFile(filepath.Clean(path)); err == nil {
		body, _, _ := strings.Cut(unwrap(string(raw)), "+")
		delete(r.ever, body)
	}
}

// forgetLost gives up what an operation may lose by its rules.
func (r *orderRun) forgetLost() {
	have := make(map[string]bool)
	for _, body := range r.allEdits() {
		body, _, _ = strings.Cut(body, "+")
		have[body] = true
	}
	for body := range r.ever {
		if !have[body] {
			delete(r.ever, body)
		}
	}
}

// assertNoEditLost wants every edit outside the snapshots, which the next command
// may delete.
func (r *orderRun) assertNoEditLost() {
	r.t.Helper()
	edits := make(map[string]string, len(r.ever))
	for body := range r.ever {
		edits[body] = body
	}
	r.assertEditsSomewhere(edits)
	guard := r.guard()
	for rel, body := range r.contents() {
		if (strings.HasPrefix(body, "edit ") || body == "mine") && !strings.Contains(body, "+") && guard.Recorded(filepath.Join(r.home, rel)) {
			r.t.Errorf("%s: the ledger takes %q in %s for KaikiDE's", r.log, body, rel)
		}
	}
}

func (r *orderRun) userFile() string {
	name := []string{"a.lua", "b.lua", "c.lua", "shared.lua", "shared.lua"}[r.rng.IntN(5)]
	return filepath.Join(r.cfg, "hypr", "user.d", name)
}

// rename is the user, or a dotfiles tool, switching one file without kaiki.
func (r *orderRun) rename() {
	path := r.userFile()
	from, to := path, path+receipt.OffSuffix
	if _, err := os.Lstat(from); err != nil {
		from, to = to, from
	}
	if _, err := os.Lstat(from); err != nil || r.legacy || r.betweenPacks(path) {
		return
	}
	if _, err := os.Lstat(to); err == nil {
		return
	}
	if err := os.Rename(from, to); err != nil {
		r.t.Fatal(err)
	}
	r.renamed[path] = true
	r.log += ", rename " + filepath.Base(from)
}

func (r *orderRun) editOff() {
	path := r.userFile() + receipt.OffSuffix
	if _, err := os.Stat(path); err == nil {
		r.write(path)
		r.log += ", edit " + filepath.Base(path)
	}
}

// leftover is what a killed write leaves, or a file of the user's that is called
// like one.
func (r *orderRun) leftover() {
	dir := filepath.Join(r.cfg, "nvim")
	raw, err := os.ReadFile(filepath.Clean(filepath.Join(dir, "init.lua")))
	if err != nil || r.legacy {
		return
	}
	path := filepath.Join(dir, fmt.Sprintf(".init.lua.kaiki-tmp-%016x", r.rng.Uint64()))
	r.log += ", leftover"
	if r.rng.IntN(2) == 0 {
		r.write(path)
		return
	}
	if strings.HasPrefix(string(raw), "edit ") {
		raw = nil
	}
	mustWriteFile(r.t, path, string(raw[:r.rng.IntN(len(raw)+1)]))
}

// assertCarriedOut looks for the outcome of every action a report lists.
func (r *orderRun) assertCarriedOut(actions []deploy.ActionResult) {
	r.t.Helper()
	last := make(map[string]string)
	for _, a := range actions {
		if a.Name != "receipt" {
			last[a.Path] = a.Status
		}
	}
	for path, status := range last {
		_, err := os.Lstat(path)
		_, offErr := os.Lstat(path + receipt.OffSuffix)
		ok := true
		switch status {
		case "applied", "restored", "kept", "changed":
			ok = err == nil
		case "removed":
			ok = err != nil
		case "enabled":
			ok = err == nil && offErr != nil
		case "disabled":
			ok = err != nil || filepath.Ext(path) != ".lua"
		}
		if !ok {
			r.t.Errorf("%s: %s is called %s: %v", r.log, path, status, err)
		}
	}
}

// assertPluginsAgree compares plugins.json with the receipts. The user of these
// sequences switches no plugin themselves.
func (r *orderRun) assertPluginsAgree(receipts []receipt.Receipt) {
	r.t.Helper()
	var state struct{ Disabled []string }
	if raw, err := os.ReadFile(filepath.Join(r.cfg, "kaiki", "plugins.json")); err == nil {
		if err := json.Unmarshal(raw, &state); err != nil {
			r.t.Fatal(err)
		}
	}
	var off []string
	for _, rec := range receipts {
		for _, f := range rec.Files {
			if f.Module != deploy.PackModulePlugins {
				continue
			}
			if f.Off == rec.Enabled {
				r.t.Errorf("%s: %s is enabled: %v, and its plugin is off: %v", r.log, rec.Name, rec.Enabled, f.Off)
			}
			if f.Off {
				off = append(off, filepath.Base(filepath.Dir(f.Path)))
			}
		}
	}
	if !slices.Equal(off, state.Disabled) {
		r.t.Errorf("%s: plugins.json has %q off, the receipts %q", r.log, state.Disabled, off)
	}
}

// readOnly before a folder stands for an apply that cannot write there.
const readOnly = "read-only "

func (r *orderRun) unwritable() string {
	dirs := []string{".config/hypr/user.d", ".config/kaiki/templates", ".config/nvim", ".local/share/fonts/kaiki", ".local/share/fonts/kaiki"}
	return dirs[r.rng.IntN(len(dirs))]
}

// breakAt has the next run stop at the stage, or fail at a folder it cannot write
// to, until the returned function is called.
func (r *orderRun) breakAt(stage string) func() {
	dir, isDir := strings.CutPrefix(stage, readOnly)
	if !isDir {
		r.svc.BeforeStage(failAt(stage))
		return func() { r.svc.BeforeStage(nil) }
	}
	dir = filepath.Join(r.home, dir)
	if _, err := os.Stat(dir); err != nil {
		return func() {}
	}
	chmod := func(mode os.FileMode) {
		if err := os.Chmod(dir, mode); err != nil {
			r.t.Fatalf("%s: %v", r.log, err)
		}
	}
	chmod(0o500)
	return func() { chmod(0o700) }
}

func (r *orderRun) rollbackTwice() {
	for range 2 {
		if len(r.ids) > 0 {
			r.rollbackRun(len(r.ids) - 1)
		}
	}
}
