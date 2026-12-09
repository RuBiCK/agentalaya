package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/RuBiCK/agentalaya/internal/columns"
	"github.com/RuBiCK/agentalaya/internal/config"
)

func columnIDs() []string { return columns.IDs() }

// picker is the column chooser: enabled columns first, in display order.
type picker struct {
	ids    []string
	on     map[string]bool
	cursor int
}

func newPicker(current []string) picker {
	p := picker{ids: slices.Clone(current), on: map[string]bool{}}
	for _, id := range current {
		p.on[id] = true
	}
	for _, id := range columns.IDs() {
		if !p.on[id] {
			p.ids = append(p.ids, id)
		}
	}
	return p
}

func (p picker) selection() []string {
	var out []string
	for _, id := range p.ids {
		if p.on[id] {
			out = append(out, id)
		}
	}
	return out
}

func (p *picker) shift(delta int) {
	j := p.cursor + delta
	if j < 0 || j >= len(p.ids) {
		return
	}
	p.ids[p.cursor], p.ids[j] = p.ids[j], p.ids[p.cursor]
	p.cursor = j
}

func (m Model) handlePicker(key string) (tea.Model, tea.Cmd) {
	p := &m.picker
	switch key {
	case "esc", "q":
		m.mode = modeNormal
	case "j", "down":
		p.cursor = min(p.cursor+1, len(p.ids)-1)
	case "k", "up":
		p.cursor = max(p.cursor-1, 0)
	case "g":
		p.cursor = 0
	case "G":
		p.cursor = len(p.ids) - 1
	case "J":
		p.shift(1)
	case "K":
		p.shift(-1)
	case "space", "x":
		id := p.ids[p.cursor]
		p.on[id] = !p.on[id]
	case "enter", "w":
		sel := p.selection()
		if len(sel) == 0 {
			m.setFlash("select at least one column", true)
			return m, nil
		}
		m.cfg.Columns, m.mode = sel, modeNormal
		if key == "w" {
			if err := config.SaveColumns(m.cfgPath, sel); err != nil {
				m.setFlash("save failed: "+err.Error(), true)
			} else {
				m.setFlash("columns saved to "+m.cfgPath, false)
			}
		}
	}
	return m, nil
}
