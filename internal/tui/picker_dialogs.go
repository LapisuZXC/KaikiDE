package tui

import (
	"fmt"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// ConfirmModel is a deterministic tea.Model for Yes/No confirmation dialogs.
type ConfirmModel struct {
	prompt    string
	confirmed bool
	canceled  bool
	styles    uiStyles
}

// NewConfirmModel constructs a confirmation dialog (defaulting to No).
func NewConfirmModel(prompt string, p Palette) ConfirmModel {
	return ConfirmModel{prompt: prompt, styles: buildStyles(p)}
}

// Init implements tea.Model.
func (m ConfirmModel) Init() tea.Cmd { return nil }

// Confirmed returns true when the user explicitly confirms.
func (m ConfirmModel) Confirmed() bool { return m.confirmed }

// Canceled returns true if the dialog was canceled with Esc/Ctrl+C.
func (m ConfirmModel) Canceled() bool { return m.canceled }

// Update handles y/n, arrow keys, Enter, and Esc.
func (m ConfirmModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	km, ok := msg.(tea.KeyMsg)
	if !ok {
		return m, nil
	}
	switch km.String() {
	case "y", "Y":
		m.confirmed = true
		return m, tea.Quit
	case "n", "N":
		m.confirmed = false
		return m, tea.Quit
	case "left", "right", "h", "l", "tab":
		m.confirmed = !m.confirmed
		return m, nil
	case "enter":
		return m, tea.Quit
	case "esc", "ctrl+c", "q":
		m.canceled = true
		return m, tea.Quit
	}
	return m, nil
}

// View renders the confirmation dialog.
func (m ConfirmModel) View() string {
	noBtn, yesBtn := m.styles.tabIdle.Render("No"), m.styles.tabIdle.Render("Yes")
	if m.confirmed {
		yesBtn = m.styles.itemDanger.Render("[ Yes ]")
	} else {
		noBtn = m.styles.tabActive.Render("[ No ]")
	}
	body := fmt.Sprintf("%s\n\n%s   %s\n\n%s",
		m.styles.title.Render(m.prompt),
		noBtn,
		yesBtn,
		m.styles.footer.Render("y yes · n no · enter confirm · esc cancel"),
	)
	return m.styles.promptBox.Render(body)
}

// SecretModel is a deterministic tea.Model for masked password input.
type SecretModel struct {
	prompt   string
	input    textinput.Model
	value    string
	canceled bool
	styles   uiStyles
}

// NewSecretModel builds a password input model (EchoPassword).
func NewSecretModel(prompt string, p Palette) SecretModel {
	ti := textinput.New()
	ti.Placeholder = "Enter password..."
	ti.EchoMode = textinput.EchoPassword
	ti.EchoCharacter = '•'
	ti.CharLimit = 128
	ti.Width = 40
	ti.Focus()
	return SecretModel{prompt: prompt, input: ti, styles: buildStyles(p)}
}

// Init implements tea.Model.
func (m SecretModel) Init() tea.Cmd { return textinput.Blink }

// Value returns the entered secret.
func (m SecretModel) Value() string { return m.value }

// Canceled reports whether password input was canceled.
func (m SecretModel) Canceled() bool { return m.canceled }

// Update handles character typing, Enter, and Esc.
func (m SecretModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "ctrl+c":
			m.canceled = true
			return m, tea.Quit
		case "enter":
			m.value = m.input.Value()
			return m, tea.Quit
		}
	}
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

// View renders the password input prompt.
func (m SecretModel) View() string {
	body := fmt.Sprintf("%s\n\n%s\n\n%s",
		m.styles.title.Render(m.prompt),
		m.input.View(),
		m.styles.footer.Render("enter submit · esc cancel"),
	)
	return m.styles.promptBox.Render(body)
}

func clampIndex(cur, total int) int {
	if total <= 0 || cur < 0 {
		return 0
	}
	if cur >= total {
		return total - 1
	}
	return cur
}

func maxListRows(termHeight, reserved int) int {
	rows := termHeight - reserved
	if rows < 5 {
		return 5
	}
	if rows > 20 {
		return 20
	}
	return rows
}

func visibleWindow(cursor, total, maxRows int) (int, int) {
	if total <= maxRows {
		return 0, total
	}
	start := cursor - maxRows/2
	if start < 0 {
		start = 0
	}
	if start+maxRows > total {
		start = total - maxRows
	}
	return start, start + maxRows
}
