package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/RuBiCK/agentalaya/internal/columns"
	"github.com/RuBiCK/agentalaya/internal/session"
)

// Colours are the terminal's own palette, so they follow the user's theme.
var (
	styleTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	styleHeader   = lipgloss.NewStyle().Bold(true).Underline(true)
	styleSelected = lipgloss.NewStyle().Reverse(true).Bold(true)
	styleDim      = lipgloss.NewStyle().Faint(true)
	styleErr      = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("1"))
	styleOK       = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleUser     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("4"))
	styleAgent    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("5"))
)

func statusStyle(s session.Status) lipgloss.Style {
	switch s {
	case session.StatusBlocked:
		return styleErr
	case session.StatusBusy:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	case session.StatusIdle:
		return styleOK
	case session.StatusDone:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	default:
		return styleDim
	}
}

// fit truncates or pads s to exactly width cells.
func fit(s string, width int, right bool) string {
	if width <= 0 {
		return ""
	}
	s = ansi.Truncate(s, width, "…")
	pad := strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
	if right {
		return pad + s
	}
	return s + pad
}

// bodyHeight is the space between the header line and the footer line.
func (m Model) bodyHeight() int { return max(3, m.height-2) }

func (m Model) previewHeight() int {
	if !m.showPreview || m.bodyHeight() < 10 {
		return 0
	}
	return max(5, m.bodyHeight()*m.cfg.Preview.Height/100)
}

// tableHeight is the number of session rows that fit.
func (m Model) tableHeight() int { return max(1, m.bodyHeight()-m.previewHeight()-1) }

// View implements tea.Model.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	v.WindowTitle = "agentalaya"
	return v
}

func (m Model) render() string {
	var body []string
	switch {
	case m.mode == modeHelp:
		body = m.helpView()
	case m.mode == modeColumns:
		body = m.pickerView()
	case m.mode == modeForm:
		body = m.formView()
	case m.showProjects:
		body = m.projectsView()
	default:
		body = m.tableView()
		if h := m.previewHeight(); h > 0 {
			body = append(body, m.previewView(h)...)
		}
	}
	h := m.bodyHeight()
	for len(body) < h {
		body = append(body, "")
	}
	lines := append([]string{m.headerView()}, body[:h]...)
	lines = append(lines, m.footerView())
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], m.width, "…")
	}
	return strings.Join(lines, "\n")
}

func (m Model) headerView() string {
	count := map[session.Status]int{}
	for _, s := range m.all {
		count[s.Status]++
	}
	parts := []string{styleTitle.Render("agentalaya"), fmt.Sprintf("%d sessions", len(m.all))}
	for _, st := range []session.Status{session.StatusBlocked, session.StatusBusy, session.StatusIdle, session.StatusDone, session.StatusInactive} {
		if count[st] > 0 {
			parts = append(parts, statusStyle(st).Render(fmt.Sprintf("%s %d %s", columns.Icon(st), count[st], st)))
		}
	}
	if m.history {
		parts = append(parts, "+history")
	}
	if m.filter != "" && m.mode != modeFilter {
		parts = append(parts, "filter: "+m.filter)
	}
	if m.warning != "" {
		parts = append(parts, styleErr.Render(m.warning))
	}
	return strings.Join(parts, "  ")
}

func (m Model) tableView() []string {
	cols, widths := columns.Layout(m.cfg.Columns, m.width-2)
	head := make([]string, len(cols))
	for i, c := range cols {
		h := c.Header
		if c.ID == m.sortBy {
			if m.reverse {
				h += "↑"
			} else {
				h += "↓"
			}
		}
		head[i] = fit(h, widths[i], c.Right)
	}
	out := []string{"  " + styleHeader.Render(strings.Join(head, "  "))}
	if len(m.rows) == 0 {
		msg := "loading sessions…"
		if m.loaded && m.filter != "" {
			msg = "nothing matches the filter (esc clears it)"
		} else if m.loaded {
			msg = fmt.Sprintf("no running sessions. %s starts one, %s shows past ones.", m.keys.label("new"), m.keys.label("history"))
		}
		out = append(out, "  "+styleDim.Render(msg))
	}
	h := m.tableHeight()
	now := m.now()
	for i := m.offset; i < len(m.rows) && i < m.offset+h; i++ {
		s := m.rows[i]
		cells := make([]string, len(cols))
		for j, c := range cols {
			cells[j] = fit(c.Value(s, now), widths[j], c.Right)
			if c.ID == "status" && i != m.cursor {
				cells[j] = statusStyle(s.Status).Render(cells[j])
			}
		}
		row := strings.Join(cells, "  ")
		if i == m.cursor {
			// The marker keeps the selection visible without colour.
			out = append(out, styleSelected.Render("> "+row))
		} else {
			out = append(out, "  "+row)
		}
	}
	for len(out) < h+1 {
		out = append(out, "")
	}
	return out
}

// previewLines renders the selected conversation, oldest first.
func (m Model) previewLines() []string {
	s, ok := m.current()
	if !ok || m.previewID != s.ID {
		return nil
	}
	width := max(20, m.width-4)
	var out []string
	for _, msg := range m.preview {
		label := styleAgent.Render("agent")
		if msg.Role == "user" {
			label = styleUser.Render("you")
		}
		out = append(out, label)
		var text []string
		for _, l := range strings.Split(msg.Text, "\n") {
			if l = session.Clean(l); l != "" {
				text = append(text, strings.Split(ansi.Wrap(l, width, ""), "\n")...)
			}
		}
		// Keep the end of long replies: it usually says what happens next.
		if len(text) > 12 {
			text = append([]string{"…"}, text[len(text)-11:]...)
		}
		for _, l := range text {
			out = append(out, "  "+l)
		}
	}
	return out
}

func (m Model) previewView(height int) []string {
	s, ok := m.current()
	title := "preview"
	if ok {
		title = s.Title()
		// Branch first: a long path must not push it off the screen.
		var info []string
		if s.Branch != "" {
			info = append(info, "⎇ "+s.Branch)
		}
		if s.IsWorktree {
			info = append(info, "worktree "+s.WorktreeName)
		}
		info = append(info, s.CWD)
		title += "  " + session.Clean(strings.Join(info, "  "))
	}
	rule := "── " + ansi.Truncate(title, max(0, m.width-6), "…") + " "
	rule += strings.Repeat("─", max(0, m.width-ansi.StringWidth(rule)))
	out := []string{styleDim.Render(rule)}
	lines := m.previewLines()
	n := height - 1
	if len(lines) == 0 && ok {
		lines = []string{styleDim.Render("  no conversation to show yet")}
	}
	end := max(min(n, len(lines)), len(lines)-m.previewScroll)
	start := max(0, end-n)
	return append(out, lines[start:end]...)
}

func (m Model) projectsView() []string {
	nameW, branchW := 22, 22
	out := []string{"  " + styleHeader.Render(fit("PROJECT", nameW, false)+"  "+fit("BRANCH", branchW, false)+"  SESSIONS  PATH / WORKTREES")}
	if len(m.projects) == 0 {
		return append(out, styleDim.Render("  no projects yet"))
	}
	var rows []string
	selected := 0
	for i, p := range m.projects {
		branch := p.Branch
		if !p.IsRepo {
			branch = "(not git)"
		}
		row := fit(session.Clean(p.Name), nameW, false) + "  " + fit(session.Clean(branch), branchW, false) + "  " +
			fit(fmt.Sprintf("%d", len(p.Sessions)), 8, true) + "  " + session.Clean(p.Root)
		if i == m.projectCursor {
			selected = len(rows)
			rows = append(rows, styleSelected.Render("> "+row))
		} else {
			rows = append(rows, "  "+row)
		}
		for _, w := range p.Worktrees {
			rows = append(rows, styleDim.Render("    ↳ "+fit(session.Clean(w.Branch), nameW+branchW-4, false)+"  "+session.Clean(w.Path)))
		}
	}
	start := max(0, min(selected-m.bodyHeight()/2, len(rows)-(m.bodyHeight()-1)))
	return append(out, rows[start:]...)
}

func (m Model) helpView() []string {
	out := []string{styleHeader.Render("Keys") + styleDim.Render("   (press any key to close)"), ""}
	var entries []string
	for _, b := range m.keys.bindings {
		entries = append(entries, "  "+fit(strings.Join(b.keys, " "), 16, false)+" "+b.help)
	}
	if len(entries)+2 <= m.bodyHeight() || m.width < 110 {
		return append(out, entries...)
	}
	half := (len(entries) + 1) / 2
	for i := range half {
		line := fit(entries[i], 62, false)
		if i+half < len(entries) {
			line += entries[i+half]
		}
		out = append(out, line)
	}
	return out
}

func (m Model) pickerView() []string {
	out := []string{styleHeader.Render("Columns") + styleDim.Render("   space toggle · J/K reorder · enter apply · w apply and save · esc cancel"), ""}
	n := max(1, m.bodyHeight()-2)
	start := max(0, min(m.picker.cursor-n/2, len(m.picker.ids)-n))
	for i := start; i < len(m.picker.ids) && i < start+n; i++ {
		c, _ := columns.Get(m.picker.ids[i])
		box := "[ ]"
		if m.picker.on[c.ID] {
			box = "[x]"
		}
		row := box + " " + fit(c.ID, 14, false) + " " + c.Help
		if i == m.picker.cursor {
			out = append(out, styleSelected.Render("> "+row))
		} else {
			out = append(out, "  "+row)
		}
	}
	return out
}

func (m Model) formView() []string {
	f := m.form
	line := func(field int, label, value string) string {
		if f.field == field {
			return styleSelected.Render("> "+fit(label, 15, false)) + " " + value + "█"
		}
		return "  " + fit(label, 15, false) + " " + value
	}
	box := "[ ] run in the current checkout"
	switch {
	case !f.git.IsRepo:
		box = "[-] not a git repository"
	case f.worktree:
		box = "[x] create a new git worktree"
	}
	where := make([]string, len(f.places))
	for i, p := range f.places {
		where[i] = " " + p + " "
		if p == f.where {
			where[i] = "[" + p + "]"
		}
	}
	gitLine := ""
	if f.git.IsRepo {
		gitLine = styleDim.Render("                  " + f.git.Project + " is on ⎇ " + f.git.Branch)
	}
	out := []string{styleHeader.Render("New session"), "",
		line(fieldDir, "Directory", f.dir), gitLine,
		line(fieldWorktree, "Worktree", box),
	}
	if f.worktree && f.git.IsRepo {
		out = append(out, line(fieldWorktreeName, "Worktree name", f.worktreeName))
	}
	return append(out,
		line(fieldName, "Session name", f.name),
		line(fieldPrompt, "First prompt", f.prompt),
		line(fieldWhere, "Open in", strings.Join(where, " ")),
		"",
		styleDim.Render("  tab/↓ next · space toggle · ctrl+n/ctrl+p known projects · enter start · esc cancel"),
	)
}

func (m Model) footerView() string {
	switch m.mode {
	case modeFilter:
		return "/" + m.filter + "█"
	case modeCommand:
		return ":" + m.command + "█"
	case modeForm, modeHelp, modeColumns:
		if m.flash == "" {
			return "" // these screens show their own keys
		}
	case modeConfirm:
		warn := ""
		if m.confirm.Kind == session.KindInteractive && m.confirm.Status == session.StatusBusy {
			warn = " It is working right now; its current step will be cut off."
		}
		return styleErr.Render(fmt.Sprintf("Stop session %q?%s [y/N]", m.confirm.Title(), warn))
	}
	if m.flash != "" {
		if m.flashIsErr {
			return styleErr.Render(m.flash)
		}
		return styleOK.Render(m.flash)
	}
	var hints []string
	list := []struct{ action, text string }{
		{"enter", "go"}, {"filter", "filter"}, {"new", "new"}, {"projects", "projects"},
		{"history", "history"}, {"columns", "columns"}, {"help", "help"}, {"quit", "quit"},
	}
	if m.showProjects {
		list = []struct{ action, text string }{{"enter", "sessions"}, {"new", "new"}, {"back", "back"}, {"quit", "quit"}}
	}
	for _, h := range list {
		hints = append(hints, m.keys.label(h.action)+" "+h.text)
	}
	return styleDim.Render(strings.Join(hints, " · "))
}
