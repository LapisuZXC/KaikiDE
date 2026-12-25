package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/LapisuZXC/KaikiDE/internal/calendar"
	"github.com/LapisuZXC/KaikiDE/internal/menu"
	"github.com/LapisuZXC/KaikiDE/internal/protocol"
	"github.com/LapisuZXC/KaikiDE/internal/theme"
)

type inputMode int

const (
	inputNone inputMode = iota
	inputSearch
	inputConfirm
	inputPassword
	inputAddTask
)

type pendingConfirm struct {
	prompt string
	kind   string
	target string
}

type modeLoadedMsg struct {
	seq      int
	mode     Mode
	calDay   string
	keybinds []menu.KeybindEntry
	wifi     menu.WiFiState
	clips    []menu.ClipEntry
	themes   []theme.Summary
	calItems []calendar.DayItem
	pomo     calendar.PomodoroState
	err      error
}

type actionResultMsg struct {
	status string
	reload bool
	pomo   *calendar.PomodoroState
	err    error
}

type paletteUpdatedMsg struct {
	palette Palette
}

type daemonEventMsg struct {
	event protocol.Event
	ok    bool
}

// Model implements the interactive multi-tab KaikiDE TUI over tea.Model.
type Model struct {
	ctx      context.Context
	backend  Backend
	mode     Mode
	events   <-chan protocol.Event
	nowFn    func() time.Time
	calDay   time.Time
	palette  Palette
	styles   uiStyles
	width    int
	height   int
	cursor   int
	input    inputMode
	search   textinput.Model
	promptIn textinput.Model
	confirm  pendingConfirm
	passSSID string
	status   string
	errText  string
	loading  bool
	loadSeq  int
	hidden   []Mode

	keybinds []menu.KeybindEntry
	wifi     menu.WiFiState
	power    []menu.PowerAction
	clips    []menu.ClipEntry
	themes   []theme.Summary
	calItems []calendar.DayItem
	// calItemsDay is the day calItems belong to. It trails calDay while the next
	// day loads, and a key pressed meanwhile acts on the rows on screen.
	calItemsDay string
	pomo        calendar.PomodoroState
}

// NewModel creates a deterministic tea.Model for the given mode and Backend without starting a TTY.
func NewModel(ctx context.Context, cfg Config) Model {
	if ctx == nil {
		ctx = context.Background()
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	mode := cfg.Mode
	if mode == "" {
		mode = ModeKeybinds
	}
	pal := cfg.Palette
	if pal.Accent1 == "" {
		pal = DefaultPalette()
	}
	searchIn := textinput.New()
	searchIn.Placeholder = "Filter (RU/EN/JP)..."
	searchIn.CharLimit = 128
	searchIn.Width = 44

	promptIn := textinput.New()
	promptIn.CharLimit = 160
	promptIn.Width = 48

	var power []menu.PowerAction
	if cfg.Backend != nil {
		power = cfg.Backend.PowerActions()
	}

	return Model{
		ctx:      ctx,
		backend:  cfg.Backend,
		mode:     mode,
		nowFn:    nowFn,
		calDay:   nowFn(),
		palette:  pal,
		styles:   buildStyles(pal),
		width:    96,
		height:   26,
		search:   searchIn,
		promptIn: promptIn,
		power:    power,
		loading:  cfg.Backend != nil,
		hidden:   cfg.Hidden,
	}
}

// WithEvents attaches a live event channel from kaikid (or a test channel).
func (m Model) WithEvents(ch <-chan protocol.Event) Model {
	m.events = ch
	return m
}

// Mode returns the current active TUI mode.
func (m Model) Mode() Mode { return m.mode }

// Palette returns the active TUI palette.
func (m Model) Palette() Palette { return m.palette }

// Status returns the latest status banner or error message.
func (m Model) Status() string {
	if m.errText != "" {
		return m.errText
	}
	return m.status
}

// Run starts the full-screen terminal TUI with live kaiki.sock events and clean shutdown.
func Run(ctx context.Context, cfg Config) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if cfg.Backend == nil {
		return ErrNoBackend
	}
	if err := requireInteractiveTTY(); err != nil {
		return err
	}
	if cfg.Palette.Accent1 == "" {
		if resolved, err := cfg.Backend.CurrentTheme(ctx); err == nil {
			cfg.Palette = PaletteFromTheme(resolved)
		} else {
			cfg.Palette = DefaultPalette()
		}
	}
	evCh, stopSub, err := cfg.Backend.Subscribe(ctx)
	if err != nil {
		return err
	}
	if stopSub != nil {
		defer stopSub()
	}
	m := NewModel(ctx, cfg).WithEvents(evCh)
	_, runErr := tea.NewProgram(m, tea.WithContext(ctx), tea.WithAltScreen()).Run()
	return runErr
}

// Init kicks off initial mode loading and subscribes to live events.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.loadModeCmd(m.mode, m.loadSeq)}
	if m.events != nil {
		cmds = append(cmds, waitDaemonEventCmd(m.events))
	}
	return tea.Batch(cmds...)
}

// Update handles Bubbletea messages: key presses, resize, async replies, and kaikid events.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case modeLoadedMsg:
		return m.applyModeLoaded(msg), nil
	case actionResultMsg:
		return m.applyActionResult(msg)
	case paletteUpdatedMsg:
		m.palette = msg.palette
		m.styles = buildStyles(msg.palette)
		return m, nil
	case daemonEventMsg:
		return m.handleDaemonEvent(msg)
	case tea.KeyMsg:
		return m.handleKey(msg)
	default:
		return m.updateActiveInput(msg)
	}
}

func (m Model) updateActiveInput(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch m.input {
	case inputSearch:
		m.search, cmd = m.search.Update(msg)
	case inputPassword, inputAddTask:
		m.promptIn, cmd = m.promptIn.Update(msg)
	}
	return m, cmd
}

func (m Model) applyModeLoaded(msg modeLoadedMsg) Model {
	if m.isStaleLoad(msg) {
		return m
	}
	m.loading = false
	if msg.err != nil {
		m.errText = msg.err.Error()
		return m
	}
	m.errText = ""
	switch msg.mode {
	case ModeKeybinds:
		m.keybinds = msg.keybinds
	case ModeWiFi:
		m.wifi = msg.wifi
	case ModeClip:
		m.clips = msg.clips
	case ModeTheme:
		m.themes = msg.themes
	case ModeCalendar:
		m.calItems, m.calItemsDay = msg.calItems, msg.calDay
	case ModePomodoro:
		m.pomo = msg.pomo
	}
	m.cursor = clampIndex(m.cursor, len(m.visibleListItems()))
	return m
}

func (m Model) isStaleLoad(msg modeLoadedMsg) bool {
	if msg.mode != m.mode || msg.seq != m.loadSeq {
		return true
	}
	return msg.mode == ModeCalendar && msg.calDay != m.formatCalDay()
}

func (m Model) applyActionResult(msg actionResultMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		m.errText = msg.err.Error()
		if !msg.reload {
			return m, nil
		}
		// The load that follows clears errText; the status line keeps the reason.
		m.status = m.errText
		m.loadSeq++
		return m, m.loadModeCmd(m.mode, m.loadSeq)
	}
	m.errText = ""
	if msg.status != "" {
		m.status = msg.status
	}
	if msg.pomo != nil {
		m.pomo = *msg.pomo
	}
	if !msg.reload {
		return m, nil
	}
	m.loadSeq++
	cmds := []tea.Cmd{m.loadModeCmd(m.mode, m.loadSeq)}
	if m.mode == ModeTheme {
		cmds = append(cmds, m.reloadPaletteCmd())
	}
	return m, tea.Batch(cmds...)
}

func (m Model) handleDaemonEvent(msg daemonEventMsg) (tea.Model, tea.Cmd) {
	if !msg.ok {
		return m, nil
	}
	cmds := []tea.Cmd{waitDaemonEventCmd(m.events)}
	switch msg.event.Topic {
	case protocol.TopicTheme:
		cmds = append(cmds, m.reloadPaletteCmd())
		if m.mode == ModeTheme {
			m.loadSeq++
			cmds = append(cmds, m.loadModeCmd(ModeTheme, m.loadSeq))
		}
	case protocol.TopicCalendar:
		if m.mode == ModeCalendar {
			m.loadSeq++
			cmds = append(cmds, m.loadModeCmd(ModeCalendar, m.loadSeq))
		}
	case protocol.TopicPomodoro:
		if m.mode == ModePomodoro {
			m.loadSeq++
			cmds = append(cmds, m.loadModeCmd(ModePomodoro, m.loadSeq))
		}
	}
	return m, tea.Batch(cmds...)
}

func waitDaemonEventCmd(ch <-chan protocol.Event) tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-ch
		return daemonEventMsg{event: ev, ok: ok}
	}
}

func (m Model) reloadPaletteCmd() tea.Cmd {
	ctx, backend := m.ctx, m.backend
	return func() tea.Msg {
		if backend == nil {
			return nil
		}
		resolved, err := backend.CurrentTheme(ctx)
		if err != nil {
			return nil
		}
		return paletteUpdatedMsg{palette: PaletteFromTheme(resolved)}
	}
}

func (m Model) formatCalDay() string {
	return m.calDay.Format("2006-01-02")
}

func matchesFilter(query string, fields ...string) bool {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return true
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), needle) {
			return true
		}
	}
	return false
}

func formatMMSS(sec int) string {
	if sec < 0 {
		sec = 0
	}
	return fmt.Sprintf("%02d:%02d", sec/60, sec%60)
}
