package deploy_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

func notesManifest(t *testing.T, version int, notes ...string) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"version": version, "name": "kaiki-nvim", "notes": notes})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func notesPack(t *testing.T, manifest string) string {
	t.Helper()
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pack.json"), manifest)
	mustWriteFile(t, filepath.Join(root, "themes", "x.json"), `{"id":"x"}`+"\n")
	return root
}

// A pack tells the user what it cannot do itself (a step to run once). The
// notes are in the plan and in the report of the apply, apart from the notes
// kaiki writes, in either format version.
func TestPackNotesReachPlanAndReport(t *testing.T) {
	t.Parallel()
	want := []string{
		"Run `kaiki theme switch <theme>` once so nvim picks up the KaikiDE colors.",
		"日本語のメモ — non-ASCII text is fine.",
	}
	for _, version := range []int{1, 2} {
		root := notesPack(t, notesManifest(t, version, want...))
		svc := newPackTestService(t)
		for _, dryRun := range []bool{true, false} {
			rep := applyPack(t, svc, deploy.PackOptions{Path: root, DryRun: dryRun})
			if !slices.Equal(rep.PackNotes, want) {
				t.Errorf("version %d dry-run=%v: PackNotes = %q, want %q", version, dryRun, rep.PackNotes, want)
			}
			if len(rep.Notes) != 0 {
				t.Errorf("version %d dry-run=%v: kaiki's own Notes = %q, want none", version, dryRun, rep.Notes)
			}
		}
	}
}

func TestPackNotesAtTheLimitsAreAccepted(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("é", 200) // 200 characters, 400 bytes
	root := notesPack(t, notesManifest(t, 2, long, "b", "c", "d", "e"))
	rep := applyPack(t, newPackTestService(t), deploy.PackOptions{Path: root, DryRun: true})
	if len(rep.PackNotes) != 5 || rep.PackNotes[0] != long {
		t.Errorf("PackNotes = %q", rep.PackNotes)
	}
}

// A note is printed in the plan the user agrees to, and the pack may come
// from any repository: text that could redraw the terminal, hide part of
// itself or pass for a line of the plan makes the pack invalid.
func TestPackNotesValidation(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"six notes":            notesManifest(t, 2, "a", "b", "c", "d", "e", "f"),
		"too long":             notesManifest(t, 2, strings.Repeat("a", 201)),
		"empty":                notesManifest(t, 2, ""),
		"only a space":         notesManifest(t, 2, " "),
		"newline":              notesManifest(t, 2, "ok\nApplied pack x"),
		"carriage return":      notesManifest(t, 2, "ok\rApplied"),
		"tab":                  notesManifest(t, 2, "a\tb"),
		"ANSI escape":          notesManifest(t, 2, "a\x1b[2Jb"),
		"C1 control":           notesManifest(t, 2, "a\u009bb"),
		"bidi override":        notesManifest(t, 2, "a\u202eb"),
		"bidi isolate":         notesManifest(t, 2, "a\u2066b"),
		"zero-width space":     notesManifest(t, 2, "a\u200bb"),
		"zero-width joiner":    notesManifest(t, 2, "a\u200db"),
		"byte order mark":      notesManifest(t, 2, "a\ufeffb"),
		"soft hyphen":          notesManifest(t, 2, "a\u00adb"),
		"line separator":       notesManifest(t, 2, "a\u2028b"),
		"no-break space":       notesManifest(t, 2, "a\u00a0b"),
		"blank braille":        notesManifest(t, 2, "a\u2800b"),
		"hangul filler":        notesManifest(t, 2, "a\u3164b"),
		"variation selector":   notesManifest(t, 2, "a\ufe0fb"),
		"variation selector 2": notesManifest(t, 2, "a\U000e0100b"),
		"mongolian selector":   notesManifest(t, 2, "a\u180bb"),
		"null notehead":        notesManifest(t, 2, "a\U0001d159b"),
		"khitan filler":        notesManifest(t, 2, "a\U00016fe4b"),
		"hieroglyph mirror":    notesManifest(t, 2, "a\U00013440b"),
		"leading space":        notesManifest(t, 2, " a"),
		"trailing space":       notesManifest(t, 2, "a "),
		"two spaces in a row":  notesManifest(t, 2, "a  b"),
		"version 1, bad note":  notesManifest(t, 1, "a\x1b[0mb"),
		"not a list":           `{"version": 2, "notes": "one note"}`,
		"not a list of string": `{"version": 2, "notes": [1]}`,
	}
	for name, manifest := range cases {
		root := notesPack(t, manifest)
		_, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{Path: root, DryRun: true})
		if !errors.Is(err, deploy.ErrInvalidPack) {
			t.Errorf("%s: err = %v, want ErrInvalidPack", name, err)
		}
	}
}

// The error names the note, so the pack's author finds it.
func TestPackNotesErrorNamesTheNote(t *testing.T) {
	t.Parallel()
	root := notesPack(t, notesManifest(t, 2, "fine", "bad\u202enote"))
	_, err := newPackTestService(t).ApplyPack(context.Background(), deploy.PackOptions{Path: root, DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "pack.json notes[1]") {
		t.Errorf("err = %v, want it to name pack.json notes[1]", err)
	}
}
