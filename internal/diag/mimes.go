package diag

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// MimeEntry pairs a MIME type with its default .desktop handler.
type MimeEntry struct {
	MIME    string `json:"mime"`
	Handler string `json:"handler"`
}

// MimeReport holds default-handler results across the KaikiDE MIME matrix.
type MimeReport struct {
	Entries []MimeEntry `json:"entries"`
}

func defaultMIMETypes() []string {
	return []string{
		"text/plain",
		"text/x-log",
		"application/json",
		"text/yaml",
		"application/toml",
		"text/xml",
		"text/csv",
		"text/x-python",
		"text/x-shellscript",
		"text/x-lua",
		"text/markdown",
		"text/html",
		"x-scheme-handler/http",
		"application/pdf",
		"application/epub+zip",
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		"image/png",
		"image/webp",
		"video/mp4",
		"video/x-matroska",
		"audio/mpeg",
		"audio/flac",
		"application/zip",
		"inode/directory",
	}
}

// Mimes queries default MIME handlers via `xdg-mime query default`.
func (s *Service) Mimes(ctx context.Context) (MimeReport, error) {
	if s.runner == nil {
		return MimeReport{}, fmt.Errorf("%w: command runner not configured", ErrUnavailable)
	}
	types := defaultMIMETypes()
	rep := MimeReport{Entries: make([]MimeEntry, 0, len(types))}
	for _, m := range types {
		if err := ctx.Err(); err != nil {
			return MimeReport{}, err
		}
		out, _, err := s.runner.Run(ctx, "xdg-mime", "query", "default", m)
		if errors.Is(err, exec.ErrNotFound) {
			return MimeReport{}, fmt.Errorf("%w: xdg-mime: %w", ErrUnavailable, err)
		}
		if ctx.Err() != nil {
			return MimeReport{}, ctx.Err()
		}
		handler := strings.TrimSpace(out)
		if err != nil || handler == "" {
			handler = "(none)"
		}
		rep.Entries = append(rep.Entries, MimeEntry{
			MIME:    m,
			Handler: handler,
		})
	}
	return rep, nil
}
