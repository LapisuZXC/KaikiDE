package calendar

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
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
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []DayItem{}, nil
		}
		return nil, fmt.Errorf("read daily note: %w", err)
	}
	return ParseDayItems(string(raw)), nil
}

// MonthMarkers scans YYYY-MM-DD.md notes in the active vault for the given month.
func (s *Service) MonthMarkers(year, month int) (map[int]DayMarker, error) {
	if year < 1970 || year > 9999 || month < 1 || month > 12 {
		return nil, fmt.Errorf("%w: %04d-%02d", ErrInvalidDate, year, month)
	}
	v, _, err := s.ActiveVault()
	if err != nil {
		return nil, err
	}
	dir, err := DailyFolderPath(v)
	if err != nil {
		return nil, err
	}
	return scanMonthDir(v, dir, year, month)
}

func scanMonthDir(v Vault, dir string, year, month int) (map[int]DayMarker, error) {
	markers := make(map[int]DayMarker)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return markers, nil
		}
		return nil, fmt.Errorf("read daily dir: %w", err)
	}
	prefix := fmt.Sprintf("%04d-%02d-", year, month)
	for _, e := range entries {
		if dayNum, ok := parseDailyNoteFilename(e, prefix); ok {
			if items, lErr := LoadVaultDayItems(v, strings.TrimSuffix(e.Name(), ".md")); lErr == nil && len(items) > 0 {
				markers[dayNum] = summarizeMarkers(items)
			}
		}
	}
	return markers, nil
}

func parseDailyNoteFilename(e os.DirEntry, prefix string) (int, bool) {
	name := e.Name()
	if e.IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".md") || len(name) != 13 {
		return 0, false
	}
	dt, err := parseISODate(strings.TrimSuffix(name, ".md"))
	if err != nil {
		return 0, false
	}
	return dt.Day(), true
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

	lines, eol, err := readOrInitDailyNoteLines(path, day, dt.Weekday(), s.deps.DefaultHeading)
	if err != nil {
		return DayItem{}, err
	}
	lines, insIdx := insertUnderPlanSection(lines, newLine, s.deps.DefaultHeading)
	if err := writeFileAtomic(path, []byte(strings.Join(lines, eol)+eol)); err != nil {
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
	lines, eol, err := readExistingDailyLines(path)
	if err != nil {
		return DayItem{}, err
	}
	if err := ensureSeenLineAt(lines, lineIdx, seen); err != nil {
		return DayItem{}, err
	}
	m := checkboxRe.FindStringSubmatch(lines[lineIdx])
	mark := "x"
	if strings.EqualFold(m[2], "x") {
		mark = " "
	}
	lines[lineIdx] = fmt.Sprintf("%s[%s]%s%s", m[1], mark, m[3], m[4])
	if err := writeFileAtomic(path, []byte(strings.Join(lines, eol)+eol)); err != nil {
		return DayItem{}, fmt.Errorf("write daily note: %w", err)
	}
	it, _ := parseCheckboxLine(lineIdx, lines[lineIdx])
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
	lines, eol, err := readExistingDailyLines(path)
	if err != nil {
		return err
	}
	if err := ensureSeenLineAt(lines, lineIdx, seen); err != nil {
		return err
	}
	lines = slices.Delete(lines, lineIdx, lineIdx+1)
	out := ""
	if len(lines) > 0 {
		out = strings.Join(lines, eol) + eol
	}
	return writeFileAtomic(path, []byte(out))
}

func readOrInitDailyNoteLines(path, day string, wd time.Weekday, heading string) ([]string, string, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{fmt.Sprintf("# %s (%s)", day, weekdayShort(wd)), "", heading}, "\n", nil
		}
		return nil, "", fmt.Errorf("read daily note: %w", err)
	}
	txt := string(raw)
	return splitLines(txt), detectEOL(txt), nil
}

func readExistingDailyLines(path string) ([]string, string, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, "", fmt.Errorf("read daily note: %w", err)
	}
	txt := string(raw)
	return splitLines(txt), detectEOL(txt), nil
}

func insertUnderPlanSection(lines []string, newLine, defaultHeading string) ([]string, int) {
	secIdx := findPlanSection(lines, defaultHeading)
	if secIdx < 0 {
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		lines = append(lines, defaultHeading, newLine)
		return lines, len(lines) - 1
	}
	ins := secIdx + 1
	var fence fenceState
	for ins < len(lines) {
		if !fence.consume(lines[ins]) && strings.HasPrefix(lines[ins], "## ") {
			break
		}
		ins++
	}
	for ins > secIdx+1 && strings.TrimSpace(lines[ins-1]) == "" {
		ins--
	}
	lines = slices.Insert(lines, ins, newLine)
	return lines, ins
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
