package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"

	"github.com/RuBiCK/agentalaya/internal/session"
)

type rawAgent struct {
	PID       int    `json:"pid"`
	ID        string `json:"id"`
	CWD       string `json:"cwd"`
	Kind      string `json:"kind"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	State     string `json:"state"`
	StartedAt int64  `json:"startedAt"`
	Version   string `json:"version"`
	UpdatedAt int64  `json:"updatedAt"`
}

// parseAgents decodes `claude agents --json`, tolerating terminal escape codes
// that shell wrappers may print around the JSON.
func parseAgents(out []byte) ([]rawAgent, error) {
	clean := []byte(session.StripEscapes(string(out)))
	// Try every '[' so that stray bracketed text before the array is skipped.
	for i := bytes.IndexByte(clean, '['); i >= 0; {
		var agents []rawAgent
		if err := json.NewDecoder(bytes.NewReader(clean[i:])).Decode(&agents); err == nil {
			return agents, nil
		}
		next := bytes.IndexByte(clean[i+1:], '[')
		if next < 0 {
			break
		}
		i += next + 1
	}
	return nil, errors.New("no JSON array in agents output")
}

func mapStatus(status, state string) (session.Status, string) {
	raw := status
	if raw == "" {
		raw = state
	}
	switch raw {
	case "busy", "working", "running":
		return session.StatusBusy, raw
	case "idle":
		return session.StatusIdle, raw
	case "blocked", "waiting", "needs_input":
		return session.StatusBlocked, raw
	case "done", "stopped", "exited", "completed":
		return session.StatusDone, raw
	default:
		return session.StatusUnknown, raw
	}
}

func (a rawAgent) toSession() session.Session {
	st, raw := mapStatus(a.Status, a.State)
	kind := session.KindInteractive
	if a.Kind == "background" {
		kind = session.KindBackground
	}
	s := session.Session{
		Provider: providerName, ID: a.SessionID, ShortID: a.ID, PID: a.PID,
		Kind: kind, Status: st, StatusRaw: raw, CWD: a.CWD, Name: a.Name, Version: a.Version,
	}
	if a.StartedAt > 0 {
		s.StartedAt = time.UnixMilli(a.StartedAt)
	}
	return s
}

// Only "<pid>.json" is read: the neighbouring *.key files are secrets.
var sessionFile = regexp.MustCompile(`^\d+\.json$`)

// readSessionsDir returns the per-process records of live Claude sessions.
func readSessionsDir(root string, alive func(int) bool) (map[int]rawAgent, error) {
	dir := filepath.Join(root, "sessions")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read sessions dir: %w", err)
	}
	out := map[int]rawAgent{}
	for _, e := range entries {
		if !sessionFile.MatchString(e.Name()) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name())) // #nosec G304 -- name is validated above
		if err != nil {
			continue
		}
		var a rawAgent
		if json.Unmarshal(data, &a) != nil || a.PID <= 0 || !alive(a.PID) {
			continue
		}
		out[a.PID] = a
	}
	return out, nil
}

func processAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
