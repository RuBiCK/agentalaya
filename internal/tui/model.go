// Package tui is the interactive terminal interface.
package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RuBiCK/agentalaya/internal/app"
	"github.com/RuBiCK/agentalaya/internal/config"
	"github.com/RuBiCK/agentalaya/internal/hidden"
	"github.com/RuBiCK/agentalaya/internal/session"
	"github.com/RuBiCK/agentalaya/internal/terminal"
)

type mode int

const (
	modeNormal mode = iota
	modeFilter
	modeCommand
	modeHelp
	modeColumns
	modeConfirm
	modeForm
)

type (
	snapshotMsg struct {
		sessions []session.Session
		warning  string
		err      error
		history  bool
	}
	projectsMsg []app.Project
	previewMsg  struct {
		id       string
		messages []session.Message
		err      error
	}
	tickMsg  time.Time
	flashMsg struct {
		text  string
		isErr bool
	}
	execDoneMsg struct{ err error }
)

// Options wires the model to the outside world.
type Options struct {
	Config     config.Config
	ConfigPath string
	Collector  *app.Collector
	Terminal   terminal.Terminal
	Now        func() time.Time
}

// Model is the Bubble Tea model.
type Model struct {
	cfg       config.Config
	cfgPath   string
	collector *app.Collector
	term      terminal.Terminal
	keys      keymap
	now       func() time.Time
	run       func(*exec.Cmd) tea.Cmd // hands the screen to another program

	width, height int
	mode          mode

	all      []session.Session
	rows     []session.Session
	cursor   int
	offset   int
	selected string // id of the selected session, kept across refreshes
	loaded   bool
	loading  bool

	history bool
	filter  string
	command string
	sortBy  string
	reverse bool

	showProjects  bool
	projects      []app.Project
	projectCursor int

	showPreview   bool
	previewID     string
	preview       []session.Message
	previewScroll int

	hidden  *hidden.Set
	picker  picker
	confirm session.Session
	form    form

	flash      string
	flashIsErr bool
	flashUntil time.Time
	warning    string
}

// New builds the model.
func New(o Options) (Model, error) {
	km, err := newKeymap(o.Config.Keys)
	if err != nil {
		return Model{}, err
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	hid, err := hidden.Load(hidden.PathFor(o.ConfigPath))
	if err != nil {
		hid, _ = hidden.Load(os.DevNull) // unreadable file: start empty, never block startup
	}
	return Model{
		hidden: hid,
		cfg:    o.Config, cfgPath: o.ConfigPath, collector: o.Collector, term: o.Terminal,
		keys: km, now: o.Now, width: 100, height: 30,
		sortBy: o.Config.Sort.By, reverse: o.Config.Sort.Reverse,
		showPreview: o.Config.Preview.Enabled, loading: true,
		run: func(c *exec.Cmd) tea.Cmd {
			return tea.ExecProcess(c, func(err error) tea.Msg { return execDoneMsg{err} })
		},
	}, nil
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd { return tea.Batch(m.collect(), m.tick()) }

func (m Model) tick() tea.Cmd {
	return tea.Tick(m.cfg.RefreshInterval, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) collect() tea.Cmd {
	c, history := m.collector, m.history
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		s, w, err := c.Collect(ctx, history)
		return snapshotMsg{s, w, err, history}
	}
}

// refresh starts a collection unless one is already running.
func (m *Model) refresh() tea.Cmd {
	if m.loading {
		return nil
	}
	m.loading = true
	return m.collect()
}

func (m Model) loadProjects() tea.Cmd {
	c, all := m.collector, slices.Clone(m.all)
	return func() tea.Msg { return projectsMsg(c.Projects(context.Background(), all)) }
}

func (m Model) loadPreview() tea.Cmd {
	s, ok := m.current()
	if !ok || !m.showPreview {
		return nil
	}
	p, n := m.collector.Provider(s.Provider), m.cfg.Preview.Messages
	if p == nil {
		return nil
	}
	return func() tea.Msg {
		msgs, err := p.Preview(context.Background(), s, n)
		return previewMsg{s.ID, msgs, err}
	}
}

func (m Model) current() (session.Session, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return session.Session{}, false
	}
	return m.rows[m.cursor], true
}

// rebuild re-filters the table, keeping the cursor on the same session.
func (m *Model) rebuild() {
	visible := slices.DeleteFunc(slices.Clone(m.all), func(s session.Session) bool { return m.hidden.Has(s.ID) })
	m.rows = arrange(visible, m.filter, m.sortBy, m.reverse)
	if i := slices.IndexFunc(m.rows, func(s session.Session) bool { return s.ID == m.selected }); i >= 0 {
		m.cursor = i
	}
	m.moveTo(m.cursor)
}

func (m *Model) moveTo(i int) {
	m.cursor = max(0, min(i, len(m.rows)-1))
	if s, ok := m.current(); ok {
		m.selected = s.ID
	}
	h := m.tableHeight()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+h {
		m.offset = m.cursor - h + 1
	}
	m.offset = max(0, min(m.offset, len(m.rows)-h))
}

func (m *Model) setFlash(text string, isErr bool) {
	m.flash, m.flashIsErr = session.Clean(text), isErr
	m.flashUntil = m.now().Add(6 * time.Second)
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.moveTo(m.cursor)
	case tickMsg:
		if m.flash != "" && m.now().After(m.flashUntil) {
			m.flash = ""
		}
		return m, tea.Batch(m.refresh(), m.tick())
	case snapshotMsg:
		m.loading = false
		if msg.history != m.history {
			return m, m.refresh() // the toggle changed while collecting
		}
		m.loaded, m.warning = true, msg.warning
		if msg.err != nil {
			m.setFlash(msg.err.Error(), true)
		}
		if msg.err == nil || len(msg.sessions) > 0 {
			m.all = msg.sessions
		}
		m.rebuild()
		cmds := []tea.Cmd{m.loadPreview()}
		if m.showProjects {
			cmds = append(cmds, m.loadProjects())
		}
		return m, tea.Batch(cmds...)
	case projectsMsg:
		m.projects = msg
		m.projectCursor = max(0, min(m.projectCursor, len(m.projects)-1))
	case previewMsg:
		if s, ok := m.current(); ok && s.ID == msg.id {
			if m.previewID != msg.id {
				m.previewScroll = 0
			}
			m.previewID, m.preview = msg.id, msg.messages
			if msg.err != nil {
				m.setFlash("preview: "+msg.err.Error(), true)
			}
		}
	case flashMsg:
		m.setFlash(msg.text, msg.isErr)
		return m, m.refresh()
	case execDoneMsg:
		if msg.err != nil {
			m.setFlash("command failed: "+msg.err.Error(), true)
		}
		return m, m.refresh()
	case tea.PasteMsg:
		m.typeText(strings.Map(func(r rune) rune {
			if r < 0x20 {
				return ' '
			}
			return r
		}, msg.Content))
	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) typeText(s string) {
	switch m.mode {
	case modeFilter:
		m.filter += s
		m.rebuild()
	case modeCommand:
		m.command += s
	case modeForm:
		m.form.insert(s)
	}
}

// editLine applies a key to a one line input.
func editLine(s string, k tea.KeyPressMsg) string {
	switch k.String() {
	case "backspace", "ctrl+h":
		if r := []rune(s); len(r) > 0 {
			return string(r[:len(r)-1])
		}
		return s
	case "ctrl+u":
		return ""
	case "ctrl+w":
		t := strings.TrimRight(s, " /")
		return t[:strings.LastIndexAny(t, " /")+1]
	}
	return s + k.Text
}

func (m Model) handleKey(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := k.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch m.mode {
	case modeFilter:
		switch key {
		case "esc":
			m.filter, m.mode = "", modeNormal
		case "enter":
			m.mode = modeNormal
		case "down", "ctrl+n", "ctrl+j":
			m.moveTo(m.cursor + 1)
		case "up", "ctrl+p":
			m.moveTo(m.cursor - 1)
		default:
			m.filter = editLine(m.filter, k)
			m.cursor, m.selected = 0, ""
		}
		m.rebuild()
		return m, m.loadPreview()
	case modeCommand:
		switch key {
		case "esc":
			m.mode = modeNormal
		case "enter":
			m.mode = modeNormal
			return m.runCommand(m.command)
		default:
			m.command = editLine(m.command, k)
		}
		return m, nil
	case modeHelp:
		m.mode = modeNormal
		return m, nil
	case modeColumns:
		return m.handlePicker(key)
	case modeConfirm:
		m.mode = modeNormal
		if key != "y" && key != "Y" {
			m.setFlash("not stopped", false)
			return m, nil
		}
		return m, m.stop(m.confirm)
	case modeForm:
		return m.handleForm(k)
	}
	action := m.keys.byKey[key]
	if m.showProjects {
		return m.handleProjects(action)
	}
	return m.handleAction(action)
}

func (m Model) handleAction(action string) (tea.Model, tea.Cmd) {
	half := max(1, m.tableHeight()/2)
	switch action {
	case "quit":
		return m, tea.Quit
	case "down":
		m.moveTo(m.cursor + 1)
	case "up":
		m.moveTo(m.cursor - 1)
	case "top":
		m.moveTo(0)
	case "bottom":
		m.moveTo(len(m.rows) - 1)
	case "half_down":
		m.moveTo(m.cursor + half)
	case "half_up":
		m.moveTo(m.cursor - half)
	case "preview_up":
		m.previewScroll = min(m.previewScroll+3, max(0, len(m.previewLines())-1))
		return m, nil
	case "preview_down":
		m.previewScroll = max(0, m.previewScroll-3)
		return m, nil
	case "enter":
		return m.enter(false)
	case "open_tab":
		return m.enter(true)
	case "new":
		s, _ := m.current()
		m.openForm(s.Root)
		return m, nil
	case "stop":
		s, ok := m.current()
		if !ok {
			return m, nil
		}
		if p := m.collector.Provider(s.Provider); p == nil || !p.CanStop(s) {
			m.setFlash("this session is not running, so there is nothing to stop", true)
			return m, nil
		}
		m.confirm, m.mode = s, modeConfirm
		return m, nil
	case "hide":
		s, ok := m.current()
		if !ok {
			return m, nil
		}
		if s.Status != session.StatusDone && s.Status != session.StatusInactive {
			m.setFlash("this session is still running; stop it with x first", true)
			return m, nil
		}
		if err := m.hidden.Add(s.ID); err != nil {
			m.setFlash("could not hide: "+err.Error(), true)
			return m, nil
		}
		m.rebuild()
		m.setFlash("hidden "+s.Title()+" (:unhide shows hidden sessions again)", false)
	case "filter":
		m.mode = modeFilter
		return m, nil
	case "back":
		m.filter = ""
		m.rebuild()
	case "sort":
		i := slices.Index(m.cfg.Columns, m.sortBy)
		m.sortBy = m.cfg.Columns[(i+1)%len(m.cfg.Columns)]
		m.rebuild()
		m.setFlash("sorted by "+m.sortBy, false)
	case "reverse":
		m.reverse = !m.reverse
		m.rebuild()
	case "history":
		m.history = !m.history
		if m.history {
			m.setFlash("showing past sessions too", false)
		} else {
			m.setFlash("showing running sessions", false)
		}
		return m, m.refresh()
	case "projects":
		m.showProjects = true
		return m, m.loadProjects()
	case "columns":
		m.picker, m.mode = newPicker(m.cfg.Columns), modeColumns
		return m, nil
	case "preview":
		m.showPreview = !m.showPreview
		m.moveTo(m.cursor)
	case "yank":
		if s, ok := m.current(); ok {
			m.setFlash("copied "+s.ID, false)
			return m, copyText(s.ID)
		}
	case "refresh":
		return m, m.refresh()
	case "command":
		m.command, m.mode = "", modeCommand
		return m, nil
	case "help":
		m.mode = modeHelp
		return m, nil
	default:
		return m, nil
	}
	return m, m.loadPreview()
}

func (m Model) handleProjects(action string) (tea.Model, tea.Cmd) {
	switch action {
	case "down":
		m.projectCursor = min(m.projectCursor+1, max(0, len(m.projects)-1))
	case "up":
		m.projectCursor = max(m.projectCursor-1, 0)
	case "top":
		m.projectCursor = 0
	case "bottom":
		m.projectCursor = max(0, len(m.projects)-1)
	case "enter":
		if m.projectCursor < len(m.projects) {
			m.filter = "p:" + strings.ReplaceAll(m.projects[m.projectCursor].Name, " ", "")
			if strings.Contains(m.projects[m.projectCursor].Name, " ") {
				m.filter = ""
			}
			m.showProjects, m.cursor, m.selected = false, 0, ""
			m.rebuild()
			return m, m.loadPreview()
		}
	case "new":
		if m.projectCursor < len(m.projects) {
			m.openForm(m.projects[m.projectCursor].Root)
		}
	case "back", "projects":
		m.showProjects = false
	case "quit", "help", "command", "refresh", "history":
		return m.handleAction(action)
	}
	return m, nil
}

func (m Model) runCommand(line string) (tea.Model, tea.Cmd) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return m, nil
	}
	switch fields[0] {
	case "q", "quit":
		return m, tea.Quit
	case "s", "sessions":
		m.showProjects = false
		return m, nil
	case "p", "projects":
		return m.handleAction("projects")
	case "cols", "columns":
		m.showProjects = false
		return m.handleAction("columns")
	case "new":
		return m.handleAction("new")
	case "unhide":
		n := m.hidden.Len()
		if err := m.hidden.Clear(); err != nil {
			m.setFlash("could not unhide: "+err.Error(), true)
			return m, nil
		}
		m.rebuild()
		m.setFlash(fmt.Sprintf("%d hidden session(s) shown again", n), false)
		return m, m.loadPreview()
	case "help":
		m.mode = modeHelp
		return m, nil
	case "sort":
		if len(fields) == 2 {
			if slices.Contains(columnIDs(), fields[1]) {
				m.sortBy = fields[1]
				m.rebuild()
				return m, nil
			}
		}
		m.setFlash("usage: :sort <column>", true)
		return m, nil
	}
	m.setFlash("unknown command: "+fields[0], true)
	return m, nil
}

// enter takes the user to the selected session.
func (m Model) enter(newTab bool) (tea.Model, tea.Cmd) {
	s, ok := m.current()
	if !ok {
		return m, nil
	}
	p := m.collector.Provider(s.Provider)
	if p == nil {
		return m, nil
	}
	// A running interactive session already has a tab: go there. Resuming it
	// elsewhere would put two processes on one conversation.
	if s.Kind == session.KindInteractive {
		if s.TTY == "" || !m.term.Supported() {
			where := s.TTY
			if where == "" {
				where = "another terminal"
			}
			m.setFlash("session is open in "+where+"; jumping there needs iTerm2", true)
			return m, nil
		}
		term, tty := m.term, s.TTY
		return m, func() tea.Msg {
			if err := term.Focus(context.Background(), tty); err != nil {
				return flashMsg{err.Error(), true}
			}
			return flashMsg{"switched to the session's tab", false}
		}
	}
	argv, attach := p.AttachArgv(s)
	if !attach {
		argv = p.ResumeArgv(s)
	}
	if !isDir(s.CWD) {
		m.setFlash("directory no longer exists: "+s.CWD, true)
		return m, nil
	}
	inTab := newTab || (!attach && (m.cfg.Enter.ResumeIn == "tab" ||
		(m.cfg.Enter.ResumeIn == "auto" && m.term.Supported())))
	if inTab {
		return m, m.openTab(s.CWD, argv)
	}
	return m, m.runHere(s.CWD, argv)
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func (m Model) openTab(dir string, argv []string) tea.Cmd {
	term := m.term
	return func() tea.Msg {
		if err := term.OpenTab(context.Background(), dir, argv); err != nil {
			return flashMsg{err.Error(), true}
		}
		return flashMsg{"opened in a new tab", false}
	}
}

// runHere suspends the interface and gives this terminal to the command.
func (m Model) runHere(dir string, argv []string) tea.Cmd {
	c := exec.Command(argv[0], argv[1:]...) // #nosec G204 -- argv, no shell
	c.Dir = dir
	return m.run(c)
}

func (m Model) stop(s session.Session) tea.Cmd {
	p := m.collector.Provider(s.Provider)
	return func() tea.Msg {
		if err := p.Stop(context.Background(), s); err != nil {
			return flashMsg{"stop failed: " + err.Error(), true}
		}
		return flashMsg{"stopped " + s.Title(), false}
	}
}

func copyText(text string) tea.Cmd {
	if runtime.GOOS == "darwin" {
		return func() tea.Msg {
			c := exec.Command("pbcopy")
			c.Stdin = strings.NewReader(text)
			if err := c.Run(); err != nil {
				return flashMsg{"copy failed: " + err.Error(), true}
			}
			return nil
		}
	}
	return tea.SetClipboard(text)
}
