package gitinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t")
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

func TestRepoAndWorktree(t *testing.T) {
	ctx := context.Background()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(base, "demo-app")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	run(t, repo, "init", "-q", "-b", "main")
	run(t, repo, "commit", "-q", "--allow-empty", "-m", "first")

	got := Lookup(ctx, repo)
	if !got.IsRepo || got.Branch != "main" || got.Project != "demo-app" || got.IsWorktree {
		t.Errorf("repo: %+v", got)
	}

	wt := filepath.Join(base, "feature-x")
	run(t, repo, "worktree", "add", "-q", "-b", "feature/x", wt)
	got = Lookup(ctx, wt)
	if !got.IsWorktree || got.WorktreeName != "feature-x" || got.Project != "demo-app" || got.Root != repo || got.Branch != "feature/x" {
		t.Errorf("worktree: %+v", got)
	}
	if list := Worktrees(ctx, repo); len(list) != 2 || list[1].Branch != "feature/x" {
		t.Errorf("list: %+v", list)
	}

	run(t, repo, "checkout", "-q", "--detach")
	if got = Lookup(ctx, repo); len(got.Branch) < 3 || got.Branch[0] != '(' {
		t.Errorf("detached: %+v", got)
	}
}

func TestNotARepo(t *testing.T) {
	dir := t.TempDir()
	if got := Lookup(context.Background(), dir); got.IsRepo || got.Project != filepath.Base(dir) {
		t.Errorf("%+v", got)
	}
	if got := Lookup(context.Background(), "/does/not/exist"); got.IsRepo || got.Project != "exist" {
		t.Errorf("%+v", got)
	}
}
