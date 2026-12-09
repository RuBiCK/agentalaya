package claude

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"time"

	"github.com/RuBiCK/agentalaya/internal/session"
)

// tailMessages returns the last n conversation turns, reading at most
// tailBytes from the end of the transcript.
func tailMessages(path string, n int, tailBytes int64) ([]session.Message, error) {
	f, err := os.Open(path) // #nosec G304 -- path comes from the Claude data dir
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	start := max(info.Size()-tailBytes, 0)
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	lines := bytes.Split(data, []byte("\n"))
	if start > 0 && len(lines) > 0 {
		lines = lines[1:] // partial line
	}
	var out []session.Message
	lastID := ""
	for _, raw := range lines {
		var l line
		if json.Unmarshal(raw, &l) != nil || l.Message == nil || l.IsSidechain || l.IsMeta || l.IsCompact {
			continue
		}
		if l.Type != "user" && l.Type != "assistant" {
			continue
		}
		text := textOf(l.Message.Content)
		if text == "" || (l.Type == "user" && !isPrompt(text)) {
			continue
		}
		if l.Type == "assistant" && l.Message.ID != "" && l.Message.ID == lastID {
			out[len(out)-1].Text += "\n" + text
			continue
		}
		at, _ := time.Parse(time.RFC3339Nano, l.Timestamp)
		out = append(out, session.Message{Role: l.Type, Text: text, At: at})
		lastID = ""
		if l.Type == "assistant" {
			lastID = l.Message.ID
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	return out, nil
}
