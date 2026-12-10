// Package claude adapts Claude Code sessions. It only ever reads Claude's data.
package claude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/RuBiCK/agentalaya/internal/session"
)

const providerName = "claude"

// Options configures the provider.
type Options struct {
	Root         string // data directory, default ~/.claude
	Binary       string // claude executable, default found in PATH
	HistoryDays  int
	HistoryLimit int
	TailBytes    int64
}

// Provider implements session.Provider for Claude Code.
type Provider struct {
	opts  Options
	cache *cache
	alive func(int) bool
	// isClaude reports whether pid is still a Claude process, so a reused pid is never signalled.
	isClaude func(ctx context.Context, pid int) bool
}

var _ session.Provider = (*Provider)(nil)

// New builds a provider, filling in defaults.
func New(o Options) *Provider {
	if o.Root == "" {
		o.Root = DefaultRoot()
	}
	if o.Binary == "" {
		o.Binary = os.Getenv("AGENTALAYA_CLAUDE_BIN")
	}
	if o.Binary == "" {
		o.Binary = "claude"
	}
	if o.HistoryDays <= 0 {
		o.HistoryDays = 7
	}
	if o.HistoryLimit <= 0 {
		o.HistoryLimit = 200
	}
	if o.TailBytes <= 0 {
		o.TailBytes = 512 * 1024
	}
	return &Provider{opts: o, cache: newCache(), alive: processAlive, isClaude: looksLikeClaude}
}

// Name implements session.Provider.
func (p *Provider) Name() string { return providerName }

func (p *Provider) run(ctx context.Context, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p.opts.Binary, args...) // #nosec G204 -- argv, no shell
	cmd.Env = append(os.Environ(), "TERM=dumb")
	return cmd.Output()
}

// Discover implements session.Provider.
func (p *Provider) Discover(ctx context.Context, includeHistory bool) ([]session.Session, string, error) {
	files, filesErr := readSessionsDir(p.opts.Root, p.alive)

	var agents []rawAgent
	warning := ""
	out, err := p.run(ctx, "agents", "--json", "--all")
	if err == nil {
		agents, err = parseAgents(out)
	}
	if err != nil {
		if filesErr != nil {
			return nil, "", fmt.Errorf("claude agents failed (%w) and no fallback: %v", err, filesErr)
		}
		warning = "`claude agents` unavailable, showing live sessions only"
		for _, a := range files {
			agents = append(agents, a)
		}
		sort.Slice(agents, func(i, j int) bool { return agents[i].PID < agents[j].PID })
	}

	var sessions []session.Session
	seen := map[string]bool{}
	for _, a := range agents {
		if f, ok := files[a.PID]; ok && a.PID > 0 {
			a.Version = f.Version
		}
		s := a.toSession()
		p.enrich(&s)
		seen[s.ID] = true
		sessions = append(sessions, s)
	}
	if includeHistory {
		sessions = append(sessions, p.history(seen)...)
	}
	return sessions, warning, nil
}

func (p *Provider) enrich(s *session.Session) {
	s.Transcript = locate(p.opts.Root, s.CWD, s.ID)
	if s.Transcript == "" {
		return
	}
	sum, err := p.cache.read(s.Transcript)
	if err != nil {
		return
	}
	fill(s, sum)
}

func fill(s *session.Session, sum summary) {
	s.AITitle, s.FirstPrompt, s.LastPrompt = sum.AITitle, sum.FirstPrompt, sum.LastPrompt
	if s.LastPrompt == "" {
		s.LastPrompt = sum.lastUserText
	}
	s.Model, s.Usage, s.Messages = sum.Model, sum.total, sum.Messages
	s.LastActivity, s.Branch = sum.LastActivity, sum.GitBranch
	if s.CWD == "" {
		s.CWD = sum.CWD
	}
}

// history lists recently used sessions that are not running.
func (p *Provider) history(seen map[string]bool) []session.Session {
	paths, err := filepath.Glob(filepath.Join(p.opts.Root, "projects", "*", "*.jsonl"))
	if err != nil {
		return nil
	}
	type file struct {
		path, id string
		mod      time.Time
	}
	cutoff := time.Now().AddDate(0, 0, -p.opts.HistoryDays)
	var files []file
	for _, path := range paths {
		id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		info, err := os.Stat(path)
		if err != nil || seen[id] || !safeID.MatchString(id) || info.ModTime().Before(cutoff) {
			continue
		}
		files = append(files, file{path, id, info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	var out []session.Session
	for _, f := range files {
		if len(out) >= p.opts.HistoryLimit {
			break
		}
		sum, err := p.cache.read(f.path)
		if err != nil || sum.CWD == "" || sum.Messages == 0 {
			continue
		}
		s := session.Session{Provider: providerName, ID: f.id, Kind: session.KindHistory,
			Status: session.StatusInactive, Transcript: f.path}
		fill(&s, sum)
		if s.LastActivity.IsZero() {
			s.LastActivity = f.mod
		}
		out = append(out, s)
	}
	return out
}

// Preview implements session.Provider.
func (p *Provider) Preview(_ context.Context, s session.Session, n int) ([]session.Message, error) {
	if s.Transcript == "" {
		return nil, nil
	}
	return tailMessages(s.Transcript, n, p.opts.TailBytes)
}

// ResumeArgv implements session.Provider.
func (p *Provider) ResumeArgv(s session.Session) []string {
	return []string{p.opts.Binary, "--resume", s.ID}
}

// AttachArgv implements session.Provider.
func (p *Provider) AttachArgv(s session.Session) ([]string, bool) {
	if s.Kind != session.KindBackground || s.ShortID == "" {
		return nil, false
	}
	return []string{p.opts.Binary, "attach", s.ShortID}, true
}

// NewArgv implements session.Provider.
func (p *Provider) NewArgv(o session.NewOpts) []string {
	argv := []string{p.opts.Binary}
	if o.Name != "" {
		argv = append(argv, "--name="+o.Name)
	}
	if o.Background {
		argv = append(argv, "--bg")
	}
	if o.Worktree {
		if o.WorktreeName != "" {
			argv = append(argv, "--worktree="+o.WorktreeName)
		} else {
			argv = append(argv, "--worktree")
		}
	}
	if o.Prompt != "" {
		// "--" stops the prompt being read as a flag or as the worktree name.
		argv = append(argv, "--", o.Prompt)
	}
	return argv
}

// CanStop implements session.Provider. Background sessions are stopped with
// claude stop; running interactive ones, which have a live process, are asked
// to exit with SIGTERM.
func (p *Provider) CanStop(s session.Session) bool {
	switch s.Kind {
	case session.KindBackground:
		return s.ShortID != "" && s.Status != session.StatusDone
	case session.KindInteractive:
		return s.PID > 1
	}
	return false
}

// Stop implements session.Provider.
func (p *Provider) Stop(ctx context.Context, s session.Session) error {
	if !p.CanStop(s) {
		return errors.New("only running sessions can be stopped")
	}
	if s.Kind == session.KindInteractive {
		if !p.isClaude(ctx, s.PID) {
			return errors.New("process " + strconv.Itoa(s.PID) + " is no longer a Claude session; refresh and try again")
		}
		proc, err := os.FindProcess(s.PID)
		if err != nil {
			return err
		}
		return proc.Signal(syscall.SIGTERM)
	}
	_, err := p.run(ctx, "stop", s.ShortID)
	return err
}

// looksLikeClaude checks the command line of pid for "claude".
func looksLikeClaude(ctx context.Context, pid int) bool {
	out, err := exec.CommandContext(ctx, "ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output() // #nosec G204
	return err == nil && strings.Contains(strings.ToLower(string(out)), "claude")
}
