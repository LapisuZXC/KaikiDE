package tui

import (
	"fmt"
	"strings"
)

// View renders the full TUI frame: tabs, active view body, modal prompt, and key hint footer.
func (m Model) View() string {
	var b strings.Builder
	b.WriteString(m.renderTabs())
	b.WriteString("\n\n")

	if m.input == inputSearch || m.search.Value() != "" {
		b.WriteString(m.styles.accent.Render("/ "))
		b.WriteString(m.search.View())
		b.WriteByte('\n')
	}

	switch {
	case m.input == inputConfirm:
		b.WriteString(m.renderConfirmBox())
	case m.input == inputPassword || m.input == inputAddTask:
		b.WriteString(m.renderPromptBox())
	case m.mode == ModePomodoro:
		b.WriteString(m.renderPomodoro())
	default:
		b.WriteString(m.renderListBody())
	}

	b.WriteByte('\n')
	b.WriteString(m.renderStatusLine())
	b.WriteByte('\n')
	innerW := innerFrameWidth(m.width)
	b.WriteString(m.styles.footer.Width(innerW).Render(m.footerHelp()))
	return m.styles.frame.MaxWidth(max(m.width, 40)).Render(b.String())
}

func (m Model) renderTabs() string {
	all := Modes()
	parts := make([]string, 0, len(all))
	for i, mode := range all {
		if m.isHidden(mode) {
			continue
		}
		label := fmt.Sprintf("%d:%s", i+1, mode)
		if mode == m.mode {
			parts = append(parts, m.styles.tabActive.Render(label))
		} else {
			parts = append(parts, m.styles.tabIdle.Render(label))
		}
	}
	return strings.Join(parts, " ")
}

func (m Model) renderListBody() string {
	var b strings.Builder
	if m.mode == ModeCalendar {
		b.WriteString(m.styles.title.Render("Calendar · " + m.formatCalDay()))
		b.WriteByte('\n')
	}
	if m.loading {
		b.WriteString(m.styles.muted.Render("  Loading..."))
		return b.String()
	}
	rows := m.visibleListItems()
	if len(rows) == 0 {
		b.WriteString(m.styles.muted.Render("  No items"))
		return b.String()
	}
	start, end := visibleWindow(m.cursor, len(rows), maxListRows(m.height, 9))
	lineLimit := max(innerFrameWidth(m.width)-2, 20)
	for i := start; i < end; i++ {
		r := rows[i]
		line := r.label
		if r.desc != "" {
			line += "  —  " + r.desc
		}
		line = truncateRunes(line, lineLimit)
		switch {
		case i == m.cursor:
			b.WriteString(m.styles.itemSel.Render("▸ " + line))
		case r.dangerous:
			b.WriteString(m.styles.itemDanger.Render("  " + line))
		case r.active:
			b.WriteString(m.styles.ok.Render("  " + line))
		default:
			b.WriteString(m.styles.itemNormal.Render("  " + line))
		}
		if i+1 < end {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func (m Model) renderPomodoro() string {
	st := m.pomo
	phase := st.Phase
	if phase == "" {
		phase = "focus"
	}
	status := st.Status
	if status == "" {
		status = "idle"
	}
	totalSec := st.FocusMin * 60
	if phase == "break" {
		totalSec = st.BreakMin * 60
	}
	bar := renderProgressBar(st.RemainingSec, totalSec, 24)
	lines := []string{
		m.styles.title.Render(fmt.Sprintf("Pomodoro · %s (%s)", strings.ToUpper(phase), status)),
		"",
		m.styles.accent.Render("  " + formatMMSS(st.RemainingSec) + "  " + bar),
		"",
		m.styles.itemNormal.Render(fmt.Sprintf("  Preset: %d/%d min · Sessions today: %d", st.FocusMin, st.BreakMin, st.SessionsToday)),
	}
	return strings.Join(lines, "\n")
}

func renderProgressBar(remaining, total, width int) string {
	if total <= 0 {
		return "[" + strings.Repeat("-", width) + "]"
	}
	elapsed := total - remaining
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > total {
		elapsed = total
	}
	filled := (elapsed * width) / total
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func (m Model) renderConfirmBox() string {
	return m.styles.promptBox.Render(
		m.styles.itemDanger.Render(m.confirm.prompt) + "\n\n" +
			m.styles.footer.Render("y confirm · n / esc cancel"),
	)
}

func (m Model) renderPromptBox() string {
	title := "Enter password"
	if m.input == inputAddTask {
		title = "Add task / event (" + m.formatCalDay() + ")"
	}
	return m.styles.promptBox.Render(
		m.styles.title.Render(title) + "\n\n" +
			m.promptIn.View() + "\n\n" +
			m.styles.footer.Render("enter submit · esc cancel"),
	)
}

func (m Model) renderStatusLine() string {
	if m.errText != "" {
		return m.styles.err.Render("Error: " + m.errText)
	}
	if m.status != "" {
		return m.styles.ok.Render(m.status)
	}
	return m.styles.muted.Render("Ready")
}

func (m Model) footerHelp() string {
	switch m.mode {
	case ModeCalendar:
		return "tab/1-7 tabs · j/k move · h/l/t day · a add · space toggle · d del · / search · q quit"
	case ModePomodoro:
		return "tab/1-7 tabs · space start/pause · r reset · s skip · p preset · q quit"
	case ModeClip:
		return "tab/1-7 tabs · j/k move · enter copy · d delete · W wipe · / search · q quit"
	default:
		return "tab/1-7 tabs · j/k move · enter select · / search · r reload · q quit"
	}
}

func innerFrameWidth(termWidth int) int {
	// 2 border columns + 2 padding columns.
	if termWidth <= 24 {
		return 20
	}
	return termWidth - 4
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 1 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}
