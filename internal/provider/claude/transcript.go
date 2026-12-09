package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/RuBiCK/agentalaya/internal/session"
)

type usage struct {
	Input      int64 `json:"input_tokens"`
	Output     int64 `json:"output_tokens"`
	CacheWrite int64 `json:"cache_creation_input_tokens"`
	CacheRead  int64 `json:"cache_read_input_tokens"`
}

type line struct {
	Type        string `json:"type"`
	Timestamp   string `json:"timestamp"`
	CWD         string `json:"cwd"`
	GitBranch   string `json:"gitBranch"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	IsCompact   bool   `json:"isCompactSummary"` // written by Claude, not typed
	RequestID   string `json:"requestId"`
	AITitle     string `json:"aiTitle"`
	LastPrompt  string `json:"lastPrompt"`
	Message     *struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Usage   *usage          `json:"usage"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// textOf extracts the human readable text of a message content, which is
// either a string or a list of typed blocks.
func textOf(content json.RawMessage) string {
	var s string
	if json.Unmarshal(content, &s) == nil {
		return s
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return ""
	}
	var parts []string
	for _, b := range blocks {
		if b.Type == "text" && b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// isPrompt reports whether user text was typed by a person.
func isPrompt(text string) bool {
	t := strings.TrimSpace(text)
	return t != "" && !strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "[Request interrupted")
}

// summary is what we aggregate from a transcript.
type summary struct {
	CWD, GitBranch, AITitle, FirstPrompt, LastPrompt, Model string
	LastActivity                                            time.Time
	Messages                                                int
	usageByID                                               map[string]usage
	total                                                   session.Usage
	lastUserText                                            string
}

func (s *summary) add(raw []byte) {
	var l line
	if json.Unmarshal(raw, &l) != nil {
		return
	}
	if t, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil && t.After(s.LastActivity) {
		s.LastActivity = t
	}
	if l.CWD != "" && s.CWD == "" {
		s.CWD = l.CWD
	}
	// Claude records "HEAD" for directories that are not repositories.
	if l.GitBranch != "" && l.GitBranch != "HEAD" {
		s.GitBranch = l.GitBranch
	}
	switch l.Type {
	case "ai-title":
		s.AITitle = l.AITitle
	case "last-prompt":
		s.LastPrompt = l.LastPrompt
	case "user":
		if l.Message == nil || l.IsSidechain || l.IsMeta || l.IsCompact {
			return
		}
		text := textOf(l.Message.Content)
		if !isPrompt(text) {
			return
		}
		text = truncate(text, 500)
		if s.FirstPrompt == "" {
			s.FirstPrompt = text
		}
		s.lastUserText = text
		s.Messages++
	case "assistant":
		m := l.Message
		if m == nil {
			return
		}
		if !l.IsSidechain && m.Model != "" && m.Model != "<synthetic>" {
			s.Model = m.Model
		}
		if m.Usage == nil {
			return
		}
		// One API response is written once per content block, each time with
		// the full usage, so count it once per message id.
		id := m.ID
		if id == "" {
			id = l.RequestID
		}
		if id == "" {
			s.apply(*m.Usage, 1)
			return
		}
		if prev, ok := s.usageByID[id]; ok {
			s.apply(prev, -1)
		}
		s.usageByID[id] = *m.Usage
		s.apply(*m.Usage, 1)
	}
}

func (s *summary) apply(u usage, sign int64) {
	s.total.In += sign * u.Input
	s.total.Out += sign * u.Output
	s.total.CacheRead += sign * u.CacheRead
	s.total.CacheWrite += sign * u.CacheWrite
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

type fileState struct {
	info   os.FileInfo
	offset int64
	sum    summary
}

// cache parses transcripts incrementally: only appended bytes are read again.
type cache struct {
	mu        sync.Mutex
	files     map[string]*fileState
	bytesRead int64 // for tests
}

func newCache() *cache { return &cache{files: map[string]*fileState{}} }

func (c *cache) read(path string) (summary, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		return summary{}, err
	}
	st := c.files[path]
	if st != nil && os.SameFile(st.info, info) && st.info.Size() == info.Size() && st.info.ModTime().Equal(info.ModTime()) {
		return st.sum, nil
	}
	if st == nil || !os.SameFile(st.info, info) || info.Size() < st.info.Size() {
		st = &fileState{sum: summary{usageByID: map[string]usage{}}}
		c.files[path] = st
	}
	f, err := os.Open(path) // #nosec G304 -- path comes from the Claude data dir
	if err != nil {
		return summary{}, err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(st.offset, io.SeekStart); err != nil {
		return summary{}, err
	}
	r := bufio.NewReaderSize(f, 64*1024)
	for {
		raw, err := r.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			break // an unterminated line is still being written: retry later
		}
		if err != nil {
			return summary{}, err
		}
		st.offset += int64(len(raw))
		c.bytesRead += int64(len(raw))
		st.sum.add(bytes.TrimSpace(raw))
	}
	st.info = info
	return st.sum, nil
}
