package claude

import (
	"os"
	"path/filepath"
	"regexp"
)

// DefaultRoot returns the Claude Code data directory.
func DefaultRoot() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".claude"
	}
	return filepath.Join(home, ".claude")
}

var nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)

// encodeProjectDir mirrors how Claude Code names per-project directories.
func encodeProjectDir(cwd string) string { return nonAlnum.ReplaceAllString(cwd, "-") }

var safeID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// locate finds the transcript of a session, or returns "".
func locate(root, cwd, id string) string {
	if !safeID.MatchString(id) {
		return ""
	}
	p := filepath.Join(root, "projects", encodeProjectDir(cwd), id+".jsonl")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	m, err := filepath.Glob(filepath.Join(root, "projects", "*", id+".jsonl"))
	if err != nil || len(m) == 0 {
		return ""
	}
	return m[0]
}
