package deploy

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/layout"
	"github.com/LapisuZXC/KaikiDE/internal/platform/hypridle"
)

// editorEnvFirstLine starts a file that is KaikiDE's for as long as it has the line.
const editorEnvFirstLine = layout.EditorEnvMarker

// editorEnvContent names Neovim as the session's editor (ADR-0011). systemd
// reads environment.d for the user manager, so kaikid, which opens files from
// the settings hub, and a session started through uwsm both see it.
const editorEnvContent = editorEnvFirstLine + ": KaikiDE uses Neovim as the editor (ADR-0011).\n" +
	"# Delete the first line to make this file yours, or set EDITOR in a file of your own.\n" +
	"EDITOR=nvim\n" +
	"VISUAL=nvim\n"

func (s *Service) editorEnvPath() string {
	return filepath.Join(s.deps.ConfigDir, filepath.FromSlash(layout.EditorEnvFile))
}

// editorEnvGenerated reports whether KaikiDE may write the file at path: there
// is none yet, or the one there is a regular file that carries the marker. A
// link is the user's arrangement and a file that cannot be read is not known
// to be KaikiDE's: both are left alone.
func editorEnvGenerated(path string) bool {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return true
	}
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	return err == nil && strings.Contains(string(raw), layout.EditorEnvMarker)
}

// userTookOver reports a snapshot target that is the user's by now: a file
// they removed the marker from after the apply. A rollback that replayed the
// snapshot would delete or overwrite their file. A hypridle.conf from a pack or
// from the user's own template may have no marker and still be KaikiDE's
// output, which the snapshot and the write ledger tell.
func (s *Service) userTookOver(entry BackupEntry) bool {
	switch entry.TargetPath {
	case s.editorEnvPath(), s.fishPath():
		return !editorEnvGenerated(entry.TargetPath)
	case s.hypridlePath():
		now, err := readVersion(entry.TargetPath)
		if hypridle.Generated(entry.TargetPath) || s.packWriteGuard().Owns(entry.TargetPath) {
			return false
		}
		sum := sha256Hex(now.data)
		return err != nil || (sum != entry.WrittenSHA256 && sum != entry.RestoredSHA256)
	default:
		return false
	}
}

// editorNamedElsewhere returns the name of another file in the user's
// environment.d that sets EDITOR or VISUAL, or "". systemd merges the files
// in name order and programs read VISUAL before EDITOR, so next to such a
// file ours would replace the user's choice: an earlier file loses to ours,
// and a later one that sets only EDITOR loses to our VISUAL.
func (s *Service) editorNamedElsewhere() string {
	dir := filepath.Dir(s.editorEnvPath())
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	own := filepath.Base(s.editorEnvPath())
	for _, e := range entries {
		if e.Name() == own || !strings.HasSuffix(e.Name(), ".conf") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // G304: a .conf file of the user's own environment.d, read to look for two names
		if err == nil && assignsEditor(string(raw)) {
			return e.Name()
		}
	}
	return ""
}

func assignsEditor(content string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "EDITOR=") || strings.HasPrefix(line, "VISUAL=") {
			return true
		}
	}
	return false
}

func (s *Service) applyEditorEnv(dryRun bool, rep *ApplyReport) error {
	path := s.editorEnvPath()
	skip := ""
	if !editorEnvGenerated(path) {
		skip = "user-managed file preserved"
	} else if other := s.editorNamedElsewhere(); other != "" {
		skip = "your " + other + " already sets the editor"
	}
	if skip != "" {
		rep.Actions = append(rep.Actions, ActionResult{Name: "editor-env", Status: "skipped", Path: path, Detail: skip})
		return nil
	}
	return writeOrDryRun("editor-env", path, []byte(editorEnvContent), dryRun, rep)
}
