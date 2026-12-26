package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// What the bar has room for. A longer text is cut, not refused: a program
// that shows a word someone selected does not choose its length.
const (
	maxCellText    = 60
	maxCellTooltip = 1000
)

var errCellLine = errors.New(`want one JSON object per line, {"text": "...", "tooltip": "...", "class": "..."}`)

// Cell is what a live bar cell shows now, ready for Waybar: its texts are
// Pango markup with every special character escaped.
type Cell struct {
	Text    string `json:"text"`
	Tooltip string `json:"tooltip,omitempty"`
	Class   string `json:"class,omitempty"`
}

// ParseCell reads one line a stream program printed. Keys it does not know
// are ignored, so a program written for a later KaikiDE still shows.
func ParseCell(line []byte) (Cell, error) {
	var c *Cell
	if err := json.Unmarshal(line, &c); err != nil {
		return Cell{}, fmt.Errorf("%w: %w", errCellLine, err)
	}
	if c == nil {
		return Cell{}, errCellLine
	}
	class := c.Class
	if !ValidName(class) {
		class = ""
	}
	return Cell{
		Text:    EscapeMarkup(shownText(strings.ReplaceAll(c.Text, "\n", " "), maxCellText)),
		Tooltip: EscapeMarkup(shownText(c.Tooltip, maxCellTooltip)),
		Class:   class,
	}, nil
}

// shownText drops what draws nothing or moves the cursor and cuts the rest.
func shownText(text string, limit int) string {
	text = strings.Map(func(r rune) rune {
		if r == '\n' || isShown(r) {
			return r
		}
		return -1
	}, strings.ReplaceAll(text, "\t", " "))
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

// EscapeMarkup makes a text literal where Waybar reads Pango markup.
func EscapeMarkup(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}
