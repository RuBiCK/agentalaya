// Package columns is the registry of every column the session table can show.
package columns

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RuBiCK/agentalaya/internal/session"
)

// Column describes how to render and sort one field of a session.
type Column struct {
	ID     string
	Header string
	Help   string
	Width  int // fixed width, or minimum width when Flex > 0
	Flex   int // share of the leftover space
	Right  bool
	Value  func(s session.Session, now time.Time) string
	// Compare orders two sessions in the natural direction for this column
	// (A-Z for text, biggest or most recent first for numbers and times).
	Compare func(a, b session.Session) int
}

func text(id, header, help string, width, flex int, f func(session.Session) string) Column {
	return Column{ID: id, Header: header, Help: help, Width: width, Flex: flex,
		Value: func(s session.Session, _ time.Time) string { return session.Clean(f(s)) },
		Compare: func(a, b session.Session) int {
			return cmp.Compare(strings.ToLower(f(a)), strings.ToLower(f(b)))
		}}
}

func number(id, header, help string, width int, f func(session.Session) int64, format func(int64) string) Column {
	return Column{ID: id, Header: header, Help: help, Width: width, Right: true,
		Value:   func(s session.Session, _ time.Time) string { return format(f(s)) },
		Compare: func(a, b session.Session) int { return cmp.Compare(f(b), f(a)) }}
}

func since(id, header, help string, f func(session.Session) time.Time) Column {
	return Column{ID: id, Header: header, Help: help, Width: 8, Right: true,
		Value: func(s session.Session, now time.Time) string {
			t := f(s)
			if t.IsZero() {
				return "-"
			}
			return Duration(now.Sub(t))
		},
		Compare: func(a, b session.Session) int { return f(b).Compare(f(a)) }}
}

// Tokens formats a token counter compactly: 950, 1.2k, 3.4M.
func Tokens(n int64) string {
	switch {
	case n <= 0:
		return "-"
	case n < 1000:
		return strconv.FormatInt(n, 10)
	case n < 999_950:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	default:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	}
}

// Duration formats an elapsed time compactly: 45s, 3m, 2h05m, 4d.
func Duration(d time.Duration) string {
	d = max(d, 0)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func shortModel(m string) string { return strings.TrimPrefix(m, "claude-") }

func intOrDash(n int64) string {
	if n <= 0 {
		return "-"
	}
	return strconv.FormatInt(n, 10)
}

var all = []Column{
	{ID: "status", Header: "STATUS", Help: "blocked, busy, idle, done or inactive", Width: 10,
		Value: func(s session.Session, _ time.Time) string {
			label := s.Status.String()
			if s.Status == session.StatusUnknown && s.StatusRaw != "" {
				label = session.Clean(s.StatusRaw)
			}
			return Icon(s.Status) + " " + label
		},
		Compare: func(a, b session.Session) int {
			return cmp.Or(cmp.Compare(a.Status, b.Status), b.LastActivity.Compare(a.LastActivity))
		}},
	text("project", "PROJECT", "git repository (or directory) name", 16, 0, func(s session.Session) string { return s.Project }),
	text("branch", "BRANCH", "checked out git branch", 18, 0, func(s session.Session) string { return s.Branch }),
	text("worktree", "WORKTREE", "linked git worktree, if any", 14, 0, func(s session.Session) string { return s.WorktreeName }),
	text("title", "TITLE", "what the session is about", 24, 3, session.Session.Title),
	text("name", "NAME", "session name", 20, 0, func(s session.Session) string { return s.Name }),
	text("last_prompt", "LAST PROMPT", "the last thing you asked", 20, 2, func(s session.Session) string { return s.LastPrompt }),
	text("model", "MODEL", "model of the latest reply", 12, 0, func(s session.Session) string { return shortModel(s.Model) }),
	number("tokens_in", "IN", "input tokens", 7, func(s session.Session) int64 { return s.Usage.In }, Tokens),
	number("tokens_out", "OUT", "output tokens", 7, func(s session.Session) int64 { return s.Usage.Out }, Tokens),
	number("cache_read", "CACHE R", "cache read tokens", 8, func(s session.Session) int64 { return s.Usage.CacheRead }, Tokens),
	number("cache_write", "CACHE W", "cache write tokens", 8, func(s session.Session) int64 { return s.Usage.CacheWrite }, Tokens),
	number("tokens_total", "TOKENS", "all tokens", 8, func(s session.Session) int64 { return s.Usage.Total() }, Tokens),
	number("messages", "MSGS", "prompts you have sent", 5, func(s session.Session) int64 { return int64(s.Messages) }, intOrDash),
	since("age", "OPEN", "time since the session started", func(s session.Session) time.Time { return s.StartedAt }),
	since("activity", "ACTIVE", "time since the last activity", func(s session.Session) time.Time { return s.LastActivity }),
	text("started", "STARTED", "start date and time", 12, 0, func(s session.Session) string {
		if s.StartedAt.IsZero() {
			return ""
		}
		return s.StartedAt.Format("Jan 02 15:04")
	}),
	text("cwd", "DIRECTORY", "working directory", 24, 1, func(s session.Session) string { return s.CWD }),
	text("id", "ID", "session id", 8, 0, func(s session.Session) string {
		if s.ShortID != "" {
			return s.ShortID
		}
		return s.ID[:min(8, len(s.ID))]
	}),
	number("pid", "PID", "process id", 7, func(s session.Session) int64 { return int64(s.PID) }, intOrDash),
	text("tty", "TTY", "terminal device", 8, 0, func(s session.Session) string {
		if s.TTY == "" {
			return ""
		}
		return filepath.Base(s.TTY)
	}),
	text("kind", "KIND", "interactive, background or history", 11, 0, func(s session.Session) string { return string(s.Kind) }),
	text("version", "VERSION", "agent version", 8, 0, func(s session.Session) string { return s.Version }),
	text("agent", "AGENT", "which coding agent", 8, 0, func(s session.Session) string { return s.Provider }),
}

// Icon is a shape per status, so state does not depend on colour alone.
func Icon(s session.Status) string {
	switch s {
	case session.StatusBlocked:
		return "!"
	case session.StatusBusy:
		return "●"
	case session.StatusIdle:
		return "○"
	case session.StatusDone:
		return "✓"
	case session.StatusInactive:
		return "·"
	default:
		return "?"
	}
}

// All returns every column in display order.
func All() []Column { return slices.Clone(all) }

// Get looks a column up by id.
func Get(id string) (Column, bool) {
	i := slices.IndexFunc(all, func(c Column) bool { return c.ID == id })
	if i < 0 {
		return Column{}, false
	}
	return all[i], true
}

// IDs lists every valid column id.
func IDs() []string {
	ids := make([]string, len(all))
	for i, c := range all {
		ids[i] = c.ID
	}
	return ids
}

// Layout picks the columns that fit in width (separated by two spaces) and
// returns them with their final widths. Columns that do not fit are dropped
// from the right.
func Layout(ids []string, width int) ([]Column, []int) {
	var cols []Column
	used := 0
	for _, id := range ids {
		c, ok := Get(id)
		if !ok {
			continue
		}
		need := c.Width
		if len(cols) > 0 {
			need += 2
		}
		if used+need > width && len(cols) > 0 {
			continue
		}
		used += need
		cols = append(cols, c)
	}
	widths := make([]int, len(cols))
	flex := 0
	for i, c := range cols {
		widths[i] = min(c.Width, width)
		flex += c.Flex
	}
	spare := max(width-used, 0)
	for i, c := range cols {
		if flex > 0 && c.Flex > 0 {
			widths[i] += spare * c.Flex / flex
		}
	}
	return cols, widths
}
