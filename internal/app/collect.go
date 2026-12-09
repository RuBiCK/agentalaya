// Package app combines providers, git and process information.
package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/RuBiCK/agentalaya/internal/gitinfo"
	"github.com/RuBiCK/agentalaya/internal/session"
	"github.com/RuBiCK/agentalaya/internal/terminal"
)

// Collector gathers sessions from every provider.
type Collector struct {
	Providers []session.Provider
	git       gitinfo.Cache
}

// NewCollector builds a collector.
func NewCollector(providers ...session.Provider) *Collector {
	return &Collector{Providers: providers, git: gitinfo.Cache{TTL: 10 * time.Second}}
}

// Provider returns the provider with the given name, or nil.
func (c *Collector) Provider(name string) session.Provider {
	for _, p := range c.Providers {
		if p.Name() == name {
			return p
		}
	}
	return nil
}

// Collect returns all sessions, enriched with git and terminal details. One
// failing provider does not hide the others.
func (c *Collector) Collect(ctx context.Context, history bool) ([]session.Session, string, error) {
	var all []session.Session
	var warnings []string
	var errs []error
	for _, p := range c.Providers {
		s, w, err := p.Discover(ctx, history)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if w != "" {
			warnings = append(warnings, w)
		}
		all = append(all, s...)
	}

	var pids []int
	for _, s := range all {
		if s.PID > 0 {
			pids = append(pids, s.PID)
		}
	}
	ttys := terminal.TTYs(ctx, pids)
	for i := range all {
		s := &all[i]
		s.TTY = ttys[s.PID]
		g := c.git.Lookup(ctx, s.CWD)
		s.Project, s.Root = g.Project, g.Root
		if g.IsRepo {
			// The live branch wins over the one recorded in the transcript.
			s.Branch, s.IsWorktree, s.WorktreeName = g.Branch, g.IsWorktree, g.WorktreeName
		}
	}
	return all, strings.Join(warnings, "; "), errors.Join(errs...)
}

// Project summarizes the sessions of one repository or directory.
type Project struct {
	Name      string
	Root      string
	IsRepo    bool
	Branch    string // branch of the main checkout
	Worktrees []gitinfo.Worktree
	Sessions  []session.Session
}

// Projects groups sessions by repository.
func (c *Collector) Projects(ctx context.Context, sessions []session.Session) []Project {
	byRoot := map[string]*Project{}
	for _, s := range sessions {
		p := byRoot[s.Root]
		if p == nil {
			p = &Project{Name: s.Project, Root: s.Root}
			g := c.git.Lookup(ctx, s.Root)
			if g.IsRepo {
				p.IsRepo, p.Branch = true, g.Branch
				if list := gitinfo.Worktrees(ctx, s.Root); len(list) > 1 {
					p.Worktrees = list[1:] // the first entry is the main checkout
				}
			}
			byRoot[s.Root] = p
		}
		p.Sessions = append(p.Sessions, s)
	}
	out := make([]Project, 0, len(byRoot))
	for _, p := range byRoot {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Project) int {
		return strings.Compare(strings.ToLower(a.Name)+a.Root, strings.ToLower(b.Name)+b.Root)
	})
	return out
}
