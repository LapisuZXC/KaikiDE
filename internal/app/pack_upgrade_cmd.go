package app

import (
	"fmt"
	"io"

	"github.com/LapisuZXC/KaikiDE/internal/deploy"
)

// formatPackEdited names the files that the user and the pack both changed. One
// that only the user changed stays without a word on every apply.
func formatPackEdited(w io.Writer, rep deploy.PackReport) {
	var both []deploy.EditedFile
	for _, e := range rep.Edited {
		if e.NewVersion != "" {
			both = append(both, e)
		}
	}
	if len(both) == 0 {
		return
	}
	stays, put := "stays", "is"
	if rep.DryRun {
		stays, put = "would stay", "would be"
	}
	_, _ = fmt.Fprintln(w, "You and the pack both changed:")
	for _, e := range both {
		_, _ = fmt.Fprintf(w, "  %s\n    yours %s; the pack's new version %s %s\n", e.Path, stays, put, e.NewVersion)
	}
	_, _ = fmt.Fprintf(w, "  To take the pack's version, with yours kept: apply again with --replace-edited=%s, or =%s for every file you edited\n", fileArgument(both[0].Path), deploy.ReplaceAllEdited)
}

// formatPackDropped tells what became of the files and package names that only
// the earlier version had, in the words of a removal.
func formatPackDropped(w io.Writer, rep deploy.PackReport) {
	gone := deploy.RemoveReport{
		DryRun: rep.DryRun, Returned: rep.Returned, Saved: rep.Saved, Kept: rep.Kept, KeptDirs: rep.KeptDirs,
		Packages: rep.DroppedPackages, AURPackages: rep.DroppedAURPackages,
	}
	formatPackMoved(w, gone)
	stays := packRemoveLeftovers(gone, "packages that only the earlier version needed")
	if len(stays) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "What stays of the earlier version:")
	for _, line := range stays {
		_, _ = fmt.Fprintf(w, "  %s\n", line)
	}
}
