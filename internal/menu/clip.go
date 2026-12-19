package menu

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

const clipWipeID = "clip:wipe"

// ClipEntry describes one entry from `cliphist` clipboard history.
type ClipEntry struct {
	ID      string `json:"id"`
	Preview string `json:"preview"`
	RawLine string `json:"raw_line"`
	IsImage bool   `json:"is_image"`
	Size    string `json:"size,omitempty"`
	Format  string `json:"format,omitempty"`
	Dims    string `json:"dims,omitempty"`
}

// ParseClipLine parses a `<id>\t<preview>` line from `cliphist list`.
func ParseClipLine(raw string) (ClipEntry, bool) {
	line := strings.TrimRight(raw, "\r\n")
	if line == "" {
		return ClipEntry{}, false
	}
	id, preview, ok := strings.Cut(line, "\t")
	if !ok || strings.TrimSpace(id) == "" {
		return ClipEntry{}, false
	}
	entry := ClipEntry{
		ID:      strings.TrimSpace(id),
		Preview: preview,
		RawLine: line,
	}
	if size, format, dims, isImg := parseBinaryPreview(preview); isImg {
		entry.IsImage = true
		entry.Size = size
		entry.Format = format
		entry.Dims = dims
	}
	return entry, true
}

func parseBinaryPreview(preview string) (size, format, dims string, ok bool) {
	trimmed := strings.TrimSpace(preview)
	body, hasPrefix := strings.CutPrefix(trimmed, "[[ binary data ")
	if !hasPrefix {
		return "", "", "", false
	}
	body, hasSuffix := strings.CutSuffix(body, " ]]")
	if !hasSuffix {
		return "", "", "", false
	}
	parts := strings.Fields(body)
	// cliphist formats: "<num> <unit> <fmt> <WxH>" (4 fields) or "<num><unit> <fmt> <WxH>" (3 fields).
	switch len(parts) {
	case 4:
		size, format, dims = parts[0]+" "+parts[1], strings.ToLower(parts[2]), parts[3]
	case 3:
		size, format, dims = parts[0], strings.ToLower(parts[1]), parts[2]
	default:
		return "", "", "", false
	}
	if !isDimensions(dims) {
		return "", "", "", false
	}
	return size, format, dims, true
}

func isDimensions(s string) bool {
	w, h, ok := strings.Cut(s, "x")
	if !ok || w == "" || h == "" {
		return false
	}
	wn, wErr := strconv.Atoi(w)
	hn, hErr := strconv.Atoi(h)
	return wErr == nil && hErr == nil && wn > 0 && hn > 0
}

// ClipList returns clipboard history from `cliphist list` (or ErrUnavailable if cliphist is absent).
func (s *Service) ClipList(ctx context.Context) ([]ClipEntry, error) {
	runner, err := s.requireTool("cliphist")
	if err != nil {
		return nil, err
	}
	out, stderr, runErr := runner.Run(ctx, nil, "cliphist", "list")
	if runErr != nil {
		return nil, formatCommandErr("cliphist list", stderr, runErr)
	}
	entries := []ClipEntry{}
	for _, line := range strings.Split(string(out), "\n") {
		entry, ok := ParseClipLine(line)
		if !ok {
			continue
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// ClipCopy decodes a clipboard entry via `cliphist decode` and copies its bytes with `wl-copy`.
func (s *Service) ClipCopy(ctx context.Context, rawLine string) error {
	if _, ok := ParseClipLine(rawLine); !ok {
		return fmt.Errorf("%w: malformed cliphist line", ErrInvalidEntry)
	}
	runner, err := s.requireTool("cliphist")
	if err != nil {
		return err
	}
	if _, err := s.requireTool("wl-copy"); err != nil {
		return err
	}
	decoded, decErrOut, decErr := runner.Run(ctx, []byte(rawLine), "cliphist", "decode")
	if decErr != nil {
		return formatCommandErr("cliphist decode", decErrOut, decErr)
	}
	_, copyErrOut, copyErr := runner.Run(ctx, decoded, "wl-copy")
	if copyErr != nil {
		return formatCommandErr("wl-copy", copyErrOut, copyErr)
	}
	return nil
}

// ClipDelete deletes a single entry from the `cliphist` database.
func (s *Service) ClipDelete(ctx context.Context, rawLine string) error {
	if _, ok := ParseClipLine(rawLine); !ok {
		return fmt.Errorf("%w: malformed cliphist line", ErrInvalidEntry)
	}
	runner, err := s.requireTool("cliphist")
	if err != nil {
		return err
	}
	_, stderr, runErr := runner.Run(ctx, []byte(rawLine), "cliphist", "delete")
	if runErr != nil {
		return formatCommandErr("cliphist delete", stderr, runErr)
	}
	return nil
}

// ClipWipe clears all entries from `cliphist` history.
func (s *Service) ClipWipe(ctx context.Context) error {
	runner, err := s.requireTool("cliphist")
	if err != nil {
		return err
	}
	_, stderr, runErr := runner.Run(ctx, nil, "cliphist", "wipe")
	if runErr != nil {
		return formatCommandErr("cliphist wipe", stderr, runErr)
	}
	return nil
}

// RunClipMenu opens the interactive clipboard history menu and copies or wipes entries.
func (s *Service) RunClipMenu(ctx context.Context) (ClipEntry, error) {
	picker, err := s.requirePicker()
	if err != nil {
		return ClipEntry{}, err
	}
	entries, err := s.ClipList(ctx)
	if err != nil {
		return ClipEntry{}, err
	}
	if len(entries) == 0 {
		return ClipEntry{}, ErrCanceled
	}
	picked, err := picker.Pick(ctx, "Clipboard", buildClipPickItems(entries))
	if err != nil {
		return ClipEntry{}, err
	}
	return s.handleClipSelection(ctx, picker, entries, picked.ID)
}

func (s *Service) handleClipSelection(ctx context.Context, picker Picker, entries []ClipEntry, id string) (ClipEntry, error) {
	if id == clipWipeID {
		return ClipEntry{}, s.confirmAndWipeClip(ctx, picker)
	}
	for _, entry := range entries {
		if entry.ID == id {
			if err := s.ClipCopy(ctx, entry.RawLine); err != nil {
				return entry, err
			}
			return entry, nil
		}
	}
	return ClipEntry{}, fmt.Errorf("%w: clip entry %q not found", ErrInvalidEntry, id)
}

func (s *Service) confirmAndWipeClip(ctx context.Context, picker Picker) error {
	okConfirm, err := picker.Confirm(ctx, "Wipe clipboard history?")
	if err != nil {
		return err
	}
	if !okConfirm {
		return ErrCanceled
	}
	return s.ClipWipe(ctx)
}

func buildClipPickItems(entries []ClipEntry) []PickItem {
	items := make([]PickItem, 0, len(entries)+1)
	for _, entry := range entries {
		label := entry.Preview
		desc := "text"
		if entry.IsImage {
			label = fmt.Sprintf("[image %s %s] %s", entry.Format, entry.Dims, entry.Size)
			desc = "image"
		}
		items = append(items, PickItem{
			ID:          entry.ID,
			Label:       label,
			Description: desc,
			Category:    desc,
		})
	}
	items = append(items, PickItem{
		ID:          clipWipeID,
		Label:       "Wipe clipboard history",
		Description: "Clear all cliphist entries",
		Category:    "action",
		Dangerous:   true,
	})
	return items
}
