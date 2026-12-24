package calendar

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// momentTokenRe splits a format the way Moment.js 2 does: [literal text], then
// a token (with the backslash that escapes it), then any other character.
var momentTokenRe = regexp.MustCompile(`(\[[^\[]*\])|(\\?(?:[Hh]mm(?:ss)?|Mo|MM?M?M?|Do|DDDo|DD?D?D?|ddd?d?|do?|w[ow]?|W[oW]?|Qo?|N{1,5}|YYYYYY|YYYYY|YYYY|YY|Y|y{2,4}|yo?|gg(?:ggg?)?|GG(?:GGG?)?|e|E|a|A|hh?|HH?|kk?|mm?|ss?|S{1,9}|x|X|zz?|ZZ?|LTS|LT|LL?L?L?|l{1,4}|\\))|(.)`)

// momentTokens are the tokens whose text follows from the date alone. Times of
// day are missing because a day has no single one, and the locale's weeks (w,
// gggg, e) because their start depends on Obsidian's language. Names are the
// English ones: which language Obsidian runs in is not in the vault.
func momentTokens() map[string]func(time.Time) string {
	return map[string]func(time.Time) string{
		"YYYY": isoYear,
		"Y":    isoYear,
		"YY":   func(t time.Time) string { return t.Format("06") },
		"Q":    func(t time.Time) string { return strconv.Itoa((int(t.Month())-1)/3 + 1) },
		"M":    func(t time.Time) string { return t.Format("1") },
		"MM":   func(t time.Time) string { return t.Format("01") },
		"MMM":  func(t time.Time) string { return t.Format("Jan") },
		"MMMM": func(t time.Time) string { return t.Format("January") },
		"D":    func(t time.Time) string { return t.Format("2") },
		"DD":   func(t time.Time) string { return t.Format("02") },
		"Do":   func(t time.Time) string { return ordinal(t.Day()) },
		"DDD":  func(t time.Time) string { return strconv.Itoa(t.YearDay()) },
		"DDDD": func(t time.Time) string { return t.Format("002") },
		"d":    func(t time.Time) string { return strconv.Itoa(int(t.Weekday())) },
		"dd":   func(t time.Time) string { return t.Format("Mon")[:2] },
		"ddd":  func(t time.Time) string { return t.Format("Mon") },
		"dddd": func(t time.Time) string { return t.Format("Monday") },
		"E":    func(t time.Time) string { return strconv.Itoa((int(t.Weekday())+6)%7 + 1) },
		"GGGG": func(t time.Time) string { y, _ := t.ISOWeek(); return fmt.Sprintf("%04d", y) },
		"W":    func(t time.Time) string { _, w := t.ISOWeek(); return strconv.Itoa(w) },
		"WW":   func(t time.Time) string { _, w := t.ISOWeek(); return fmt.Sprintf("%02d", w) },
	}
}

func isoYear(t time.Time) string { return t.Format("2006") }

func ordinal(n int) string {
	suffix := "th"
	if n/10 != 1 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

// dailyFormat is a vault's daily note format, taken apart once for all the days
// it names.
type dailyFormat struct {
	parts []func(time.Time) string
	// ok is false for a format kaiki cannot follow to the letter: one with a
	// token it does not map, or one that gives several days the same note.
	ok bool
}

func parseDailyFormat(format string) dailyFormat {
	var parts []func(time.Time) string
	text := func(s string) { parts = append(parts, func(time.Time) string { return s }) }
	tokens := momentTokens()
	used := make(map[string]bool)
	for _, m := range momentTokenRe.FindAllStringSubmatch(format, -1) {
		switch literal, token, other := m[1], m[2], m[3]; {
		case literal != "":
			text(literal[1 : len(literal)-1])
		case token != "":
			render, known := tokens[token]
			if !known {
				return dailyFormat{}
			}
			used[token] = true
			parts = append(parts, render)
		default:
			text(other)
		}
	}
	return dailyFormat{parts: parts, ok: namesOneDay(used)}
}

// note is the path of a day's note below the Daily Notes folder, without
// ".md", as Obsidian names it. ok is also false for a name that leaves the
// folder.
func (f dailyFormat) note(day time.Time) (name string, ok bool) {
	if !f.ok {
		return "", false
	}
	var b strings.Builder
	for _, part := range f.parts {
		b.WriteString(part(day))
	}
	name = strings.Trim(strings.TrimSpace(b.String()), "/")
	return name, isSafeRelativeFolder(name)
}

func namesOneDay(used map[string]bool) bool {
	anyOf := func(tokens ...string) bool {
		for _, t := range tokens {
			if used[t] {
				return true
			}
		}
		return false
	}
	if anyOf("YYYY", "Y", "YY") {
		if anyOf("DDD", "DDDD") || anyOf("M", "MM", "MMM", "MMMM") && anyOf("D", "DD", "Do") {
			return true
		}
	}
	return anyOf("GGGG") && anyOf("W", "WW") && anyOf("E", "d", "dd", "ddd", "dddd")
}
