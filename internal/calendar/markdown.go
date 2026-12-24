package calendar

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LapisuZXC/KaikiDE/internal/trace"
)

// LoadDayItems loads tasks and timed events from the specified day's note in the active vault.
func (s *Service) LoadDayItems(day string) ([]DayItem, error) {
	v, _, err := s.ActiveVault()
	if err != nil {
		return nil, err
	}
	return LoadVaultDayItems(v, day)
}

// LoadVaultDayItems loads tasks and timed events from the specified day's note in the given vault.
func LoadVaultDayItems(v Vault, day string) ([]DayItem, error) {
	path, err := DailyNotePath(v, day)
	if err != nil {
		return nil, err
	}
	return readDayItems(path)
}

func readDayItems(path string) ([]DayItem, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []DayItem{}, nil
		}
		return nil, fmt.Errorf("read daily note: %w", err)
	}
	return ParseDayItems(string(raw)), nil
}

// MonthMarkers counts the entries of every note the active vault has for the given month.
func (s *Service) MonthMarkers(ctx context.Context, year, month int) (map[int]DayMarker, error) {
	if year < 1970 || year > 9999 || month < 1 || month > 12 {
		return nil, fmt.Errorf("%w: %04d-%02d", ErrInvalidDate, year, month)
	}
	_, op := trace.Start(ctx, "calendar", "find-vault")
	v, _, err := s.ActiveVault()
	op.End(err)
	if err != nil {
		return nil, err
	}
	paths, err := newNotePaths(v)
	if err != nil {
		return nil, err
	}
	// A folder that cannot be read is an error, not a month without notes.
	if err := checkReadableDir(paths.dir); err != nil {
		return nil, fmt.Errorf("read daily dir: %w", err)
	}
	return monthMarkers(ctx, paths, year, time.Month(month)), nil
}

// checkReadableDir asks for one name only: a vault can keep thousands of notes
// in the folder. A missing folder is fine, its first note creates it.
func checkReadableDir(dir string) error {
	f, err := os.Open(filepath.Clean(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Readdirnames(1); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// monthMarkers asks for each day's note instead of listing the folder: a daily
// note format can spread a month over subfolders, and only the way from a day
// to its file is known for every format. A note that cannot be read has no marker.
func monthMarkers(ctx context.Context, paths *notePaths, year int, month time.Month) map[int]DayMarker {
	markers := make(map[int]DayMarker)
	for d := time.Date(year, month, 1, 0, 0, 0, 0, time.UTC); d.Month() == month; d = d.AddDate(0, 0, 1) {
		_, op := trace.Start(ctx, "calendar", "read-day")
		var items []DayItem
		path, err := paths.find(d)
		if err == nil {
			items, err = readDayItems(path)
		}
		op.End(err)
		if err == nil && len(items) > 0 {
			markers[d.Day()] = summarizeMarkers(items)
		}
	}
	return markers
}

func summarizeMarkers(items []DayItem) DayMarker {
	var m DayMarker
	for _, it := range items {
		if it.Kind == "event" {
			m.Events++
		} else {
			m.Tasks++
		}
		if !it.Done {
			m.Pending++
		}
	}
	return m
}

// AddItem non-destructively adds a task or time block to a daily note while preserving Markdown and line endings.
func (s *Service) AddItem(day, title, timeRaw string) (DayItem, error) {
	dt, err := parseISODate(day)
	if err != nil {
		return DayItem{}, err
	}
	cleanTitle := strings.TrimSpace(title)
	if cleanTitle == "" || strings.ContainsAny(cleanTitle, "\r\n") {
		return DayItem{}, fmt.Errorf("%w: title must be a non-empty single line", ErrInvalidLine)
	}
	tprefix, err := NormalizeTimeInput(timeRaw)
	if err != nil {
		return DayItem{}, err
	}
	newLine := "- [ ] " + cleanTitle
	if tprefix != "" {
		newLine = "- [ ] " + tprefix + " " + cleanTitle
	}

	s.noteMu.Lock()
	defer s.noteMu.Unlock()

	v, _, err := s.ActiveVault()
	if err != nil {
		return DayItem{}, err
	}
	path, err := DailyNotePath(v, day)
	if err != nil {
		return DayItem{}, err
	}

	note, err := readOrInitDailyNote(path, day, dt.Weekday(), s.deps.DefaultHeading)
	if err != nil {
		return DayItem{}, err
	}
	insIdx := insertUnderPlanSection(&note, newLine, s.deps.DefaultHeading)
	if err := s.write(path, []byte(note.String())); err != nil {
		return DayItem{}, fmt.Errorf("write daily note: %w", err)
	}
	it, _ := parseCheckboxLine(insIdx, newLine)
	return it, nil
}

// ToggleItem toggles a checkbox [ ] <-> [x], ensuring the line is a real checkbox outside code blocks.
// seen is the DayItem.Line the caller was shown: when the note holds something
// else on that line by now, the note stays as it is and the error is
// ErrNoteChanged. An empty seen skips that check, for a caller that has only
// the line number.
func (s *Service) ToggleItem(day string, lineIdx int, seen string) (DayItem, error) {
	s.noteMu.Lock()
	defer s.noteMu.Unlock()

	v, _, err := s.ActiveVault()
	if err != nil {
		return DayItem{}, err
	}
	path, err := DailyNotePath(v, day)
	if err != nil {
		return DayItem{}, err
	}
	note, err := readExistingDailyNote(path)
	if err != nil {
		return DayItem{}, err
	}
	if err := ensureSeenLineAt(note.lines, lineIdx, seen); err != nil {
		return DayItem{}, err
	}
	m := checkboxRe.FindStringSubmatch(note.lines[lineIdx])
	mark := "x"
	if strings.EqualFold(m[2], "x") {
		mark = " "
	}
	note.lines[lineIdx] = fmt.Sprintf("%s[%s]%s%s", m[1], mark, m[3], m[4])
	if err := s.write(path, []byte(note.String())); err != nil {
		return DayItem{}, fmt.Errorf("write daily note: %w", err)
	}
	it, _ := parseCheckboxLine(lineIdx, note.lines[lineIdx])
	return it, nil
}

// DeleteItem deletes a checkbox line from a daily note while protecting prose and headings from accidental removal.
// seen guards the line as it does for ToggleItem.
func (s *Service) DeleteItem(day string, lineIdx int, seen string) error {
	s.noteMu.Lock()
	defer s.noteMu.Unlock()

	v, _, err := s.ActiveVault()
	if err != nil {
		return err
	}
	path, err := DailyNotePath(v, day)
	if err != nil {
		return err
	}
	note, err := readExistingDailyNote(path)
	if err != nil {
		return err
	}
	if err := ensureSeenLineAt(note.lines, lineIdx, seen); err != nil {
		return err
	}
	note.remove(lineIdx)
	return s.write(path, []byte(note.String()))
}

func readOrInitDailyNote(path, day string, wd time.Weekday, heading string) (noteText, error) {
	note, err := readExistingDailyNote(path)
	if errors.Is(err, os.ErrNotExist) {
		return parseNote(fmt.Sprintf("# %s (%s)\n\n%s\n", day, weekdayShort(wd), heading)), nil
	}
	return note, err
}

func readExistingDailyNote(path string) (noteText, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return noteText{}, fmt.Errorf("read daily note: %w", err)
	}
	return parseNote(string(raw)), nil
}

// insertUnderPlanSection adds newLine at the end of the plan section, or in a
// new one at the end of the note, and returns its index.
func insertUnderPlanSection(note *noteText, newLine, defaultHeading string) int {
	secIdx := findPlanSection(note.lines, defaultHeading)
	if secIdx < 0 {
		if n := len(note.lines); n > 0 && strings.TrimSpace(note.lines[n-1]) != "" {
			note.insert(n, "")
		}
		note.insert(len(note.lines), defaultHeading)
		note.insert(len(note.lines), newLine)
		return len(note.lines) - 1
	}
	ins := secIdx + 1
	var fence fenceState
	for ins < len(note.lines) {
		if !fence.consume(note.lines[ins]) && strings.HasPrefix(note.lines[ins], "## ") {
			break
		}
		ins++
	}
	for ins > secIdx+1 && strings.TrimSpace(note.lines[ins-1]) == "" {
		ins--
	}
	note.insert(ins, newLine)
	return ins
}

func findPlanSection(lines []string, defaultHeading string) int {
	custom := strings.ToLower(strings.TrimSpace(defaultHeading))
	var fence fenceState
	for i, line := range lines {
		if fence.consume(line) {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(line))
		if lower == custom || lower == "## план дня" || lower == "## schedule" || lower == "## tasks" || lower == "## задачи" {
			return i
		}
	}
	return -1
}

func ensureSeenLineAt(lines []string, lineIdx int, seen string) error {
	err := ensureCheckboxAt(lines, lineIdx)
	if seen == "" {
		return err
	}
	if err != nil || lineText(lines[lineIdx]) != seen {
		return fmt.Errorf("%w: line %d is not that task any more", ErrNoteChanged, lineIdx)
	}
	return nil
}

func ensureCheckboxAt(lines []string, lineIdx int) error {
	if lineIdx < 0 || lineIdx >= len(lines) {
		return fmt.Errorf("%w: line %d out of range", ErrInvalidLine, lineIdx)
	}
	var fence fenceState
	for i := range lineIdx {
		fence.consume(lines[i])
	}
	if fence.consume(lines[lineIdx]) || !checkboxRe.MatchString(lines[lineIdx]) {
		return fmt.Errorf("%w: line %d is not a task checkbox", ErrInvalidLine, lineIdx)
	}
	return nil
}

func weekdayShort(wd time.Weekday) string {
	return wd.String()[:3]
}
