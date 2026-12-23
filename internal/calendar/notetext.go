package calendar

import (
	"slices"
	"strings"
)

// noteText is a note split into lines that remember how each one ended, so
// that writing it back changes nothing but the lines that were edited.
type noteText struct {
	lines []string
	// ends holds "\n" or "\r\n" for each line; "" for a last line without one.
	ends []string
}

func parseNote(content string) noteText {
	var n noteText
	for piece := range strings.SplitAfterSeq(content, "\n") {
		if piece == "" { // after the final newline
			continue
		}
		line, end := piece, ""
		for _, e := range []string{"\r\n", "\n"} {
			if rest, ok := strings.CutSuffix(piece, e); ok {
				line, end = rest, e
				break
			}
		}
		n.lines = append(n.lines, line)
		n.ends = append(n.ends, end)
	}
	return n
}

func (n *noteText) String() string {
	var b strings.Builder
	for i, line := range n.lines {
		b.WriteString(line)
		b.WriteString(n.ends[i])
	}
	return b.String()
}

// eol is what most lines end with: the ending for lines that are added.
func (n *noteText) eol() string {
	crlf := 0
	for _, e := range n.ends {
		if e == "\r\n" {
			crlf++
		}
	}
	if crlf*2 > len(n.ends) {
		return "\r\n"
	}
	return "\n"
}

// insert puts a line before line i. A note that ended without a newline
// still does when the line goes to its end.
func (n *noteText) insert(i int, line string) {
	end := n.eol()
	if i > 0 && n.ends[i-1] == "" {
		n.ends[i-1], end = end, ""
	}
	n.lines = slices.Insert(n.lines, i, line)
	n.ends = slices.Insert(n.ends, i, end)
}

func (n *noteText) remove(i int) {
	n.lines = slices.Delete(n.lines, i, i+1)
	n.ends = slices.Delete(n.ends, i, i+1)
}
