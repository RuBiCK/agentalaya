// Package session defines the provider-agnostic model of an AI agent session.
package session

import (
	"context"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Status is the activity state of a session. Lower values need attention first.
type Status int

// Known statuses, in sort priority order.
const (
	StatusBlocked Status = iota
	StatusBusy
	StatusIdle
	StatusDone
	StatusInactive
	StatusUnknown
)

// String returns the human readable status name.
func (s Status) String() string {
	switch s {
	case StatusBlocked:
		return "blocked"
	case StatusBusy:
		return "busy"
	case StatusIdle:
		return "idle"
	case StatusDone:
		return "done"
	case StatusInactive:
		return "inactive"
	default:
		return "unknown"
	}
}

// MarshalText makes statuses readable in JSON output.
func (s Status) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// Kind describes how a session is running.
type Kind string

// Session kinds.
const (
	KindInteractive Kind = "interactive"
	KindBackground  Kind = "background"
	KindHistory     Kind = "history"
)

// Usage holds token counters.
type Usage struct {
	In         int64 `json:"in"`
	Out        int64 `json:"out"`
	CacheRead  int64 `json:"cache_read"`
	CacheWrite int64 `json:"cache_write"`
}

// Total is the sum of every counter.
func (u Usage) Total() int64 { return u.In + u.Out + u.CacheRead + u.CacheWrite }

// Session is one agent conversation, live or past.
type Session struct {
	Provider     string    `json:"provider"`
	ID           string    `json:"id"`
	ShortID      string    `json:"short_id,omitempty"`
	PID          int       `json:"pid,omitempty"`
	TTY          string    `json:"tty,omitempty"`
	Kind         Kind      `json:"kind"`
	Status       Status    `json:"status"`
	StatusRaw    string    `json:"status_raw,omitempty"`
	CWD          string    `json:"cwd"`
	Root         string    `json:"root,omitempty"`
	Project      string    `json:"project"`
	Branch       string    `json:"branch,omitempty"`
	IsWorktree   bool      `json:"is_worktree"`
	WorktreeName string    `json:"worktree,omitempty"`
	Name         string    `json:"name,omitempty"`
	AITitle      string    `json:"ai_title,omitempty"`
	FirstPrompt  string    `json:"first_prompt,omitempty"`
	LastPrompt   string    `json:"last_prompt,omitempty"`
	Model        string    `json:"model,omitempty"`
	Version      string    `json:"version,omitempty"`
	Usage        Usage     `json:"usage"`
	Messages     int       `json:"messages"`
	StartedAt    time.Time `json:"started_at"`
	LastActivity time.Time `json:"last_activity"`
	Transcript   string    `json:"-"`
}

var autoName = regexp.MustCompile(`-[0-9a-f]{2}$`)

// Title is the best available description of what the session is doing.
// Auto-generated names such as "myproject-a6" are only used as a last resort.
func (s Session) Title() string {
	generated := autoName.MatchString(s.Name)
	for _, c := range []string{ifElse(generated, "", s.Name), s.AITitle, s.FirstPrompt, s.Name, s.ID} {
		if c = Clean(c); c != "" {
			return c
		}
	}
	return ""
}

func ifElse(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}

var escapes = regexp.MustCompile(`\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b\[[0-?]*[ -/]*[@-~]|\x1b.?`)

// StripEscapes removes terminal escape sequences.
func StripEscapes(s string) string { return escapes.ReplaceAllString(s, "") }

// Clean makes untrusted text safe to print on a single terminal line.
func Clean(s string) string {
	s = StripEscapes(s)
	s = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// Message is one turn shown in the preview pane.
type Message struct {
	Role string
	Text string
	At   time.Time
}

// NewOpts describes a session to be started.
type NewOpts struct {
	Dir          string
	Worktree     bool
	WorktreeName string
	Name         string
	Prompt       string
	Background   bool
}

// Provider adapts one coding agent (Claude Code, OpenCode, Codex...).
type Provider interface {
	Name() string
	// Discover returns live sessions and, if includeHistory is set, past ones.
	// A non-empty warning reports degraded operation.
	Discover(ctx context.Context, includeHistory bool) (sessions []Session, warning string, err error)
	Preview(ctx context.Context, s Session, n int) ([]Message, error)
	ResumeArgv(s Session) []string
	AttachArgv(s Session) ([]string, bool)
	NewArgv(o NewOpts) []string
	CanStop(s Session) bool
	Stop(ctx context.Context, s Session) error
}
