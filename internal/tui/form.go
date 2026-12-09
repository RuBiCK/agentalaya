package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/RuBiCK/agentalaya/internal/gitinfo"
	"github.com/RuBiCK/agentalaya/internal/session"
)

const (
	fieldDir = iota
	fieldWorktree
	fieldWorktreeName
	fieldName
	fieldPrompt
	fieldWhere
	fieldCount
)

// form collects the options of a new session.
type form struct {
	field                           int
	dir, worktreeName, name, prompt string
	worktree                        bool
	where                           string
	places                          []string
	git                             gitinfo.Info
	known                           []string // project roots to cycle through
}

func expandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p[1:], "/"))
		}
	}
	return p
}

func (m *Model) openForm(dir string) {
	if dir == "" {
		dir, _ = os.Getwd()
	}
	f := form{dir: dir, worktree: m.cfg.NewSession.Worktree}
	if m.term.Supported() {
		f.places = []string{"tab", "here", "background"}
	} else {
		f.places = []string{"here", "background"}
	}
	f.where = f.places[0]
	if slices.Contains(f.places, m.cfg.NewSession.Where) {
		f.where = m.cfg.NewSession.Where
	}
	for _, s := range m.all {
		if s.Root != "" && !slices.Contains(f.known, s.Root) {
			f.known = append(f.known, s.Root)
		}
	}
	slices.Sort(f.known)
	f.inspect()
	m.form, m.mode = f, modeForm
}

func (f *form) inspect() {
	d := expandHome(f.dir)
	f.git = gitinfo.Info{}
	if isDir(d) {
		f.git = gitinfo.Lookup(context.Background(), d)
	}
}

func (f *form) text() *string {
	switch f.field {
	case fieldDir:
		return &f.dir
	case fieldWorktreeName:
		return &f.worktreeName
	case fieldName:
		return &f.name
	case fieldPrompt:
		return &f.prompt
	}
	return nil
}

func (f *form) insert(s string) {
	if t := f.text(); t != nil {
		*t += s
		if f.field == fieldDir {
			f.inspect()
		}
	}
}

func (f *form) move(delta int) {
	f.field = (f.field + delta + fieldCount) % fieldCount
	if f.field == fieldWorktreeName && (!f.worktree || !f.git.IsRepo) {
		f.field = (f.field + delta + fieldCount) % fieldCount
	}
}

// cycleDir steps through the directories of known projects.
func (f *form) cycleDir(delta int) {
	if len(f.known) == 0 {
		return
	}
	i := slices.Index(f.known, f.dir)
	if i < 0 && delta < 0 {
		i = 0
	}
	f.dir = f.known[(i+delta+len(f.known))%len(f.known)]
	f.inspect()
}

func (m Model) handleForm(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	f := &m.form
	key := k.String()
	switch key {
	case "esc":
		m.mode = modeNormal
		return m, nil
	case "tab", "down", "ctrl+j":
		f.move(1)
		return m, nil
	case "shift+tab", "up", "ctrl+k":
		f.move(-1)
		return m, nil
	case "ctrl+n":
		f.cycleDir(1)
		return m, nil
	case "ctrl+p":
		f.cycleDir(-1)
		return m, nil
	case "enter":
		return m.submitForm()
	}
	switch f.field {
	case fieldWorktree:
		if (key == "space" || key == "h" || key == "l" || key == "left" || key == "right") && f.git.IsRepo {
			f.worktree = !f.worktree
		}
	case fieldWhere:
		i := slices.Index(f.places, f.where)
		switch key {
		case "space", "l", "right":
			f.where = f.places[(i+1)%len(f.places)]
		case "h", "left":
			f.where = f.places[(i+len(f.places)-1)%len(f.places)]
		}
	default:
		if t := f.text(); t != nil {
			*t = editLine(*t, k)
			if f.field == fieldDir {
				f.inspect()
			}
		}
	}
	return m, nil
}

func (m Model) submitForm() (tea.Model, tea.Cmd) {
	f := m.form
	dir := expandHome(strings.TrimSpace(f.dir))
	if !isDir(dir) {
		m.setFlash("not a directory: "+dir, true)
		return m, nil
	}
	if len(m.collector.Providers) == 0 {
		return m, nil
	}
	p := m.collector.Providers[0]
	opts := session.NewOpts{
		Dir: dir, Name: strings.TrimSpace(f.name), Prompt: strings.TrimSpace(f.prompt),
		Worktree: f.worktree && f.git.IsRepo, Background: f.where == "background",
	}
	if opts.Worktree {
		opts.WorktreeName = strings.TrimSpace(f.worktreeName)
	}
	if opts.Background && opts.Prompt == "" {
		m.setFlash("a background session needs a prompt", true)
		return m, nil
	}
	m.mode = modeNormal
	argv := p.NewArgv(opts)
	switch f.where {
	case "tab":
		return m, m.openTab(dir, argv)
	case "background":
		return m, func() tea.Msg {
			c := exec.Command(argv[0], argv[1:]...) // #nosec G204 -- argv, no shell
			c.Dir = dir
			if out, err := c.CombinedOutput(); err != nil {
				return flashMsg{"could not start: " + err.Error() + " " + string(out), true}
			}
			return flashMsg{"started in the background", false}
		}
	}
	return m, m.runHere(dir, argv)
}
