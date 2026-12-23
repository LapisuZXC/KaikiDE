package app_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

const packNote = "Run `kaiki theme switch <theme>` once so nvim picks up the KaikiDE colors."

func notedPack(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "nvim")
	mustWriteAppFile(t, filepath.Join(root, "pack.json"), `{"version": 2, "name": "kaiki-nvim", "notes": ["`+packNote+`", "Second note."]}`)
	mustWriteAppFile(t, filepath.Join(root, "config", "nvim", "init.lua"), "-- nvim\n")
	return root
}

// A pack's notes are printed as the pack's words, one line each, in the dry
// run, in the plan shown before the question, and after the apply.
func TestRunCLIPackApplyPrintsPackNotes(t *testing.T) {
	root := notedPack(t)
	isolateThemeHome(t)
	lines := "Note from the pack: " + packNote + "\nNote from the pack: Second note.\n"

	code, out, stderr := runPackCLI(t, "", false, "apply", "--dry-run", root)
	if code != 0 || !strings.Contains(out, lines) {
		t.Errorf("dry-run = (%d, %q, %q), want the notes", code, out, stderr)
	}

	code, out, stderr = runPackCLI(t, "n\n", true, "apply", root)
	if code != 1 || !strings.Contains(stderr, lines) || strings.Index(stderr, lines) > strings.Index(stderr, "Apply this pack?") {
		t.Errorf("declined apply = (%d, %q, %q), want the notes before the question", code, out, stderr)
	}

	code, out, stderr = runPackCLI(t, "", false, "apply", "--yes", root)
	if code != 0 || !strings.HasPrefix(out, "Applied pack ") || !strings.Contains(out, lines) {
		t.Errorf("apply = (%d, %q, %q), want the notes after the apply", code, out, stderr)
	}
}

func TestRunCLIPackApplyJSONCarriesPackNotes(t *testing.T) {
	root := notedPack(t)
	isolateThemeHome(t)
	code, out, stderr := runPackCLI(t, "", false, "--json", "apply", "--dry-run", root)
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, stderr)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	var notes []string
	if err := json.Unmarshal(raw["pack_notes"], &notes); err != nil || !slices.Equal(notes, []string{packNote, "Second note."}) {
		t.Errorf("pack_notes = %s (err=%v)", raw["pack_notes"], err)
	}
	var rep deploy.PackReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil || len(rep.Notes) != 0 {
		t.Errorf("kaiki's own notes = %q (err=%v), want none", rep.Notes, err)
	}
}
