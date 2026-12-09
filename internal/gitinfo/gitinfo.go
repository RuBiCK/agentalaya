// Package gitinfo reports the repository, branch and worktree of a directory.
package gitinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Info describes where a directory sits in git.
type Info struct {
	IsRepo       bool
	Root         string // main checkout, shared by all its worktrees
	Project      string
	Branch       string
	IsWorktree   bool
	WorktreeName string
}

// Worktree is one checkout of a repository.
type Worktree struct {
	Path   string
	Branch string
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...) // #nosec G204
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// Lookup inspects dir.
func Lookup(ctx context.Context, dir string) Info {
	info := Info{Root: dir, Project: filepath.Base(dir)}
	if dir == "" {
		info.Project = ""
		return info
	}
	out, err := git(ctx, dir, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
	if err != nil {
		return info
	}
	parts := strings.Split(out, "\n")
	if len(parts) != 2 {
		return info
	}
	top, common := filepath.Clean(parts[0]), filepath.Clean(parts[1])
	info.IsRepo, info.Root = true, top
	if filepath.Base(common) == ".git" {
		info.Root = filepath.Dir(common)
		if info.Root != top {
			info.IsWorktree, info.WorktreeName = true, filepath.Base(top)
		}
	}
	info.Project = filepath.Base(info.Root)
	if b, err := git(ctx, dir, "symbolic-ref", "--short", "-q", "HEAD"); err == nil && b != "" {
		info.Branch = b
	} else if h, err := git(ctx, dir, "rev-parse", "--short", "HEAD"); err == nil {
		info.Branch = "(" + h + ")"
	}
	return info
}

// Worktrees lists every checkout of the repository at dir.
func Worktrees(ctx context.Context, dir string) []Worktree {
	out, err := git(ctx, dir, "worktree", "list", "--porcelain")
	if err != nil {
		return nil
	}
	var list []Worktree
	for _, l := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(l, "worktree "); ok {
			list = append(list, Worktree{Path: p, Branch: "(detached)"})
		} else if b, ok := strings.CutPrefix(l, "branch refs/heads/"); ok && len(list) > 0 {
			list[len(list)-1].Branch = b
		}
	}
	return list
}

// Cache memoizes Lookup so that frequent refreshes stay cheap.
type Cache struct {
	TTL     time.Duration
	mu      sync.Mutex
	entries map[string]entry
}

type entry struct {
	info Info
	at   time.Time
}

// Lookup returns a possibly cached answer.
func (c *Cache) Lookup(ctx context.Context, dir string) Info {
	c.mu.Lock()
	e, ok := c.entries[dir]
	c.mu.Unlock()
	if ok && time.Since(e.at) < c.TTL {
		return e.info
	}
	info := Lookup(ctx, dir)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]entry{}
	}
	c.entries[dir] = entry{info, time.Now()}
	return info
}
