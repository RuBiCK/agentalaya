package tui

import (
	"slices"
	"strings"

	"github.com/sahilm/fuzzy"

	"github.com/RuBiCK/agentalaya/internal/columns"
	"github.com/RuBiCK/agentalaya/internal/session"
)

// matches reports whether every word of the query matches the session. Words
// like p:name, b:branch and s:status restrict the search to one field.
func matches(s session.Session, query string) bool {
	hay := strings.ToLower(strings.Join([]string{
		s.Project, s.Branch, s.WorktreeName, s.Title(), s.Name, s.LastPrompt, s.CWD, s.ID, s.ShortID, s.Model,
	}, "\n"))
	short := strings.ToLower(s.Project + " " + s.Title())
	for _, word := range strings.Fields(strings.ToLower(query)) {
		field, value, ok := strings.Cut(word, ":")
		switch {
		case ok && field == "p":
			if !strings.Contains(strings.ToLower(s.Project), value) {
				return false
			}
		case ok && field == "b":
			if !strings.Contains(strings.ToLower(s.Branch), value) {
				return false
			}
		case ok && field == "s":
			if !strings.HasPrefix(s.Status.String(), value) {
				return false
			}
		default:
			// Substring anywhere, or fuzzy over the short, readable fields.
			if !strings.Contains(hay, word) && (len(word) < 3 || len(fuzzy.Find(word, []string{short})) == 0) {
				return false
			}
		}
	}
	return true
}

// arrange filters and sorts sessions for display.
func arrange(all []session.Session, query, sortBy string, reverse bool) []session.Session {
	var rows []session.Session
	for _, s := range all {
		if matches(s, query) {
			rows = append(rows, s)
		}
	}
	col, ok := columns.Get(sortBy)
	if !ok {
		col, _ = columns.Get("status")
	}
	slices.SortStableFunc(rows, func(a, b session.Session) int {
		r := col.Compare(a, b)
		if r == 0 {
			r = strings.Compare(a.ID, b.ID)
		}
		if reverse {
			return -r
		}
		return r
	})
	return rows
}
