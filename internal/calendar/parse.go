package calendar

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	checkboxRe  = regexp.MustCompile(`^(\s*[-*]\s+)\[([ xX])\](\s+)(.*)$`)
	timeRangeRe = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?:\s*[-–—]\s*(\d{1,2}):(\d{2}))?\s+(.+)$`)
	timeInputRe = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?:\s*[-–—]\s*(\d{1,2}):(\d{2}))?$`)
)

// fenceState tracks open fenced code blocks per CommonMark rules (fence char, min length, no inline backticks).
type fenceState struct {
	active bool
	ch     byte
	runLen int
}

// consume updates fence state and returns true if the line belongs to a fenced block (opening, body, or closing).
func (f *fenceState) consume(line string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	if !f.active {
		ch, runLen, rest := parseFencePrefix(trimmed)
		if runLen < 3 {
			return false
		}
		// Per CommonMark, an opening backtick fence cannot contain '`' in its info string (rejects inline ```code```).
		if ch == '`' && strings.ContainsRune(rest, '`') {
			return false
		}
		f.active = true
		f.ch = ch
		f.runLen = runLen
		return true
	}
	ch, runLen, rest := parseFencePrefix(trimmed)
	if ch == f.ch && runLen >= f.runLen && strings.TrimSpace(rest) == "" {
		f.active = false
	}
	return true
}

func parseFencePrefix(s string) (byte, int, string) {
	if len(s) == 0 || (s[0] != '`' && s[0] != '~') {
		return 0, 0, s
	}
	ch := s[0]
	n := 0
	for n < len(s) && s[n] == ch {
		n++
	}
	return ch, n, s[n:]
}

// ParseDayItems extracts tasks and time blocks from a Markdown daily note, ignoring fenced code blocks.
func ParseDayItems(content string) []DayItem {
	lines := splitLines(content)
	items := make([]DayItem, 0)
	var fence fenceState

	for idx, line := range lines {
		if fence.consume(line) {
			continue
		}
		if it, ok := parseCheckboxLine(idx, line); ok {
			items = append(items, it)
		}
	}

	slices.SortFunc(items, compareDayItems)
	return items
}

// NormalizeTimeInput validates and normalizes time input (`9:30` -> `09:30`, `14:00-15:30`).
func NormalizeTimeInput(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	m := timeInputRe.FindStringSubmatch(s)
	if len(m) != 5 {
		return "", fmt.Errorf("%w: %q", ErrInvalidTime, raw)
	}
	st, ok := parseHM(m[1], m[2])
	if !ok {
		return "", fmt.Errorf("%w: start time %q", ErrInvalidTime, raw)
	}
	if m[3] != "" {
		en, ok := parseHM(m[3], m[4])
		if !ok || en <= st {
			return "", fmt.Errorf("%w: end time must be after start in %q", ErrInvalidTime, raw)
		}
		return fmt.Sprintf("%s-%s", formatMinutes(st), formatMinutes(en)), nil
	}
	return formatMinutes(st), nil
}

func parseCheckboxLine(idx int, line string) (DayItem, bool) {
	m := checkboxRe.FindStringSubmatch(line)
	if len(m) != 5 {
		return DayItem{}, false
	}
	done := strings.EqualFold(m[2], "x")
	body := strings.TrimSpace(m[4])

	if tm := timeRangeRe.FindStringSubmatch(body); len(tm) == 6 {
		if st, ok := parseHM(tm[1], tm[2]); ok {
			en, tstr := resolveEventEndAndLabel(st, tm[3], tm[4])
			return DayItem{
				LineIdx:  idx,
				Done:     done,
				Kind:     "event",
				StartMin: &st,
				EndMin:   &en,
				TimeStr:  tstr,
				Title:    strings.TrimSpace(tm[5]),
				Line:     lineText(line),
			}, true
		}
	}
	return DayItem{
		LineIdx: idx,
		Done:    done,
		Kind:    "task",
		Title:   body,
		Line:    lineText(line),
	}, true
}

// lineText is a line as clients see it. JSON cannot carry bytes that are not
// UTF-8, so a line that has some is compared the way it is sent.
func lineText(line string) string {
	return strings.ToValidUTF8(line, "\uFFFD")
}

func resolveEventEndAndLabel(st int, endH, endM string) (int, string) {
	if endH != "" {
		if en, ok := parseHM(endH, endM); ok && en > st {
			return en, fmt.Sprintf("%s–%s", formatMinutes(st), formatMinutes(en))
		}
	}
	return min(23*60+59, st+60), formatMinutes(st)
}

func compareDayItems(a, b DayItem) int {
	ak, bk := 1, 1
	if a.Kind == "event" {
		ak = 0
	}
	if b.Kind == "event" {
		bk = 0
	}
	if n := cmp.Compare(ak, bk); n != 0 {
		return n
	}
	as, bs := 9999, 9999
	if a.StartMin != nil {
		as = *a.StartMin
	}
	if b.StartMin != nil {
		bs = *b.StartMin
	}
	if n := cmp.Compare(as, bs); n != 0 {
		return n
	}
	return cmp.Compare(a.LineIdx, b.LineIdx)
}

func detectEOL(content string) string {
	if strings.Contains(content, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

func splitLines(content string) []string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	normalized = strings.TrimSuffix(normalized, "\n")
	if normalized == "" {
		return nil
	}
	return strings.Split(normalized, "\n")
}

func parseHM(hStr, mStr string) (int, bool) {
	h, err1 := strconv.Atoi(hStr)
	m, err2 := strconv.Atoi(mStr)
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

func formatMinutes(mins int) string {
	mins = max(0, min(23*60+59, mins))
	return fmt.Sprintf("%02d:%02d", mins/60, mins%60)
}
