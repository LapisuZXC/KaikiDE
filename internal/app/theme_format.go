package app

import (
	"fmt"
	"io"
	"strings"

	"github.com/LapisuZXC/KaikiDE/internal/platform/writeguard"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

func printThemeUsage(w io.Writer) {
	_, _ = fmt.Fprintln(w, "Usage: kaiki theme [--json] <list|current|validate|switch|wallpaper|fonts|ui|export|import|delete> [args...]")
}

func formatDeleteReport(w io.Writer, rep theme.DeleteReport) {
	mode := "Deleted"
	if rep.DryRun {
		mode = "Dry-run delete"
	}
	_, _ = fmt.Fprintf(w, "%s theme %s: theme_file=%v wallpapers=%d state_cleaned=%v", mode, rep.ThemeID, rep.RemovedThemeFile, rep.RemovedWallpapers, rep.CleanedState)
	if rep.RemovedCursors > 0 {
		_, _ = fmt.Fprintf(w, " cursors=%d", rep.RemovedCursors)
	}
	if rep.BackupPath != "" {
		_, _ = fmt.Fprintf(w, " backup=%s", rep.BackupPath)
	}
	_, _ = fmt.Fprintln(w)
	if rep.BuiltinRestored {
		verb := "is"
		if rep.DryRun {
			verb = "would be"
		}
		_, _ = fmt.Fprintf(w, "The built-in theme %s %s in effect again\n", rep.ThemeID, verb)
	}
}

func formatWallpaperResult(w io.Writer, res theme.WallpaperResult) {
	_, _ = fmt.Fprintf(w, "%s: %s (%d/%d)\n", res.ThemeID, res.Name, res.Index+1, res.Total)
}

func formatThemeList(w io.Writer, items []theme.Summary) {
	for _, it := range items {
		mark := " "
		if it.Active {
			mark = "*"
		}
		if it.Error != "" {
			_, _ = fmt.Fprintf(w, "%s %-18s broken: %s\n", mark, it.ID, it.Error)
			continue
		}
		_, _ = fmt.Fprintf(w, "%s %-18s %-5s %-6s %s %s\n", mark, it.ID, it.Short, it.Variant, it.IconGlyph, it.Label)
	}
}

func formatThemeValidation(w io.Writer, results []theme.ValidationResult) {
	for _, r := range results {
		tag := " OK "
		if !r.Valid {
			tag = "FAIL"
		}
		_, _ = fmt.Fprintf(w, "[%s] %s", tag, r.ID)
		if len(r.Errors) > 0 {
			_, _ = fmt.Fprintf(w, " — errors: %s", strings.Join(r.Errors, "; "))
		} else if len(r.Warnings) > 0 {
			_, _ = fmt.Fprintf(w, " — warnings: %s", strings.Join(r.Warnings, "; "))
		}
		_, _ = fmt.Fprintln(w)
	}
}

func formatApplyReport(w io.Writer, rep theme.ApplyReport) {
	mode := "Applied"
	if rep.DryRun {
		mode = "Dry-run"
	}
	_, _ = fmt.Fprintf(w, "%s theme %s (%s · %s): applied=%d skipped=%d failed=%d\n", mode, rep.ThemeID, rep.Short, rep.Variant, rep.Applied, rep.Skipped, rep.Failed)
	for _, r := range rep.Results {
		if r.Error != "" {
			_, _ = fmt.Fprintf(w, "  [%-7s] %-12s %s\n", r.Status, r.Name, r.Error)
			continue
		}
		if r.Detail != "" {
			_, _ = fmt.Fprintf(w, "  [%-7s] %-12s (%s)\n", r.Status, r.Name, r.Detail)
			continue
		}
		_, _ = fmt.Fprintf(w, "  [%-7s] %-12s (%dms)\n", r.Status, r.Name, r.DurationMS)
	}
	for _, backup := range rep.Backups {
		_, _ = fmt.Fprintf(w, "Kept your previous %s as %s\n", backupBase(backup), backup)
	}
	for _, warning := range rep.Warnings {
		_, _ = fmt.Fprintf(w, "Warning: %s\n", warning)
	}
}

// backupBase is the file a backup was taken of: foo.kaiki-backup and
// foo.kaiki-backup.2 both belong to foo.
func backupBase(backup string) string {
	if i := strings.LastIndex(backup, writeguard.BackupSuffix); i >= 0 {
		return backup[:i]
	}
	return backup
}
