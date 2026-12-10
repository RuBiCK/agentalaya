package claude

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RuBiCK/agentalaya/internal/session"
)

// The test binary doubles as a fake `claude` executable.
func TestMain(m *testing.M) {
	switch os.Getenv("AGENTALAYA_FAKE_CLAUDE") {
	case "agents":
		// Shell wrappers can print title and colour codes around the output.
		fmt.Print("\x1b]0;demo\x07\x1b]6;1;bg;red;brightness;160\x07")
		fmt.Print(`[{"pid":4242,"cwd":"/work/demo-app","kind":"interactive","startedAt":1700000000000,"sessionId":"aaaa-1111","name":"demo-app-a6","status":"idle"},
			{"id":"bbbb2222","cwd":"/work/demo-api","kind":"background","startedAt":1700000000000,"sessionId":"bbbb-2222","name":"Fix the flaky test","state":"blocked"}]`)
		fmt.Print("\x1b]0;demo\x07")
		os.Exit(0)
	case "fail":
		os.Exit(1)
	}
	os.Exit(m.Run())
}

const transcript = `{"type":"user","cwd":"/work/demo-app","gitBranch":"main","timestamp":"2026-01-02T10:00:00Z","message":{"content":"add a login page"}}
{"type":"assistant","timestamp":"2026-01-02T10:00:05Z","requestId":"r1","message":{"id":"m1","model":"claude-demo-1","content":[{"type":"thinking","thinking":"hmm"}],"usage":{"input_tokens":10,"output_tokens":1,"cache_read_input_tokens":100,"cache_creation_input_tokens":7}}}
{"type":"assistant","timestamp":"2026-01-02T10:00:06Z","requestId":"r1","message":{"id":"m1","model":"claude-demo-1","content":[{"type":"text","text":"Sure, starting now."}],"usage":{"input_tokens":10,"output_tokens":20,"cache_read_input_tokens":100,"cache_creation_input_tokens":7}}}
{"type":"user","timestamp":"2026-01-02T10:00:07Z","message":{"content":[{"type":"tool_result","content":"ok"}]}}
{"type":"user","isSidechain":true,"message":{"content":"subagent instructions"}}
{"type":"assistant","isSidechain":true,"message":{"id":"m2","model":"claude-other","content":[{"type":"text","text":"sub"}],"usage":{"input_tokens":1,"output_tokens":2}}}
not json at all
{"type":"user","isCompactSummary":true,"message":{"content":"This session is being continued from a previous conversation"}}
{"type":"something-new","payload":1}
{"type":"user","timestamp":"2026-01-02T10:01:00Z","message":{"content":[{"type":"text","text":"now add tests"}]}}
{"type":"ai-title","aiTitle":"Login page"}
{"type":"assistant","timestamp":"2026-01-02T10:01:09Z","message":{"id":"m3","model":"claude-demo-1","content":[{"type":"text","text":"Tests added."}],"usage":{"input_tokens":5,"output_tokens":6}}}
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fakeProvider(t *testing.T, mode string) (*Provider, string) {
	t.Helper()
	t.Setenv("AGENTALAYA_FAKE_CLAUDE", mode)
	root := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return New(Options{Root: root, Binary: exe}), root
}

func TestParseAgents(t *testing.T) {
	for name, tc := range map[string]struct {
		in   string
		want int
		err  bool
	}{
		"plain":           {`[{"sessionId":"a"}]`, 1, false},
		"empty":           {`[]`, 0, false},
		"osc and csi":     {"\x1b]0;t\x07\x1b[31m[{\"sessionId\":\"a\"},{\"sessionId\":\"b\"}]\x1b[0m", 2, false},
		"noise before":    {"[warn] something\n[{\"sessionId\":\"a\"}]", 1, false},
		"garbage":         {"nope", 0, true},
		"truncated array": {`[{"sessionId":`, 0, true},
	} {
		got, err := parseAgents([]byte(tc.in))
		if (err != nil) != tc.err || len(got) != tc.want {
			t.Errorf("%s: got %d agents, err %v", name, len(got), err)
		}
	}
}

func TestMapStatus(t *testing.T) {
	if s, _ := mapStatus("busy", ""); s != session.StatusBusy {
		t.Error("busy")
	}
	if s, _ := mapStatus("", "blocked"); s != session.StatusBlocked {
		t.Error("blocked")
	}
	if s, raw := mapStatus("dancing", ""); s != session.StatusUnknown || raw != "dancing" {
		t.Error("unknown status must keep its raw value")
	}
}

func TestDiscover(t *testing.T) {
	p, root := fakeProvider(t, "agents")
	writeFile(t, filepath.Join(root, "projects", "-work-demo-app", "aaaa-1111.jsonl"), transcript)
	got, warning, err := p.Discover(context.Background(), false)
	if err != nil || warning != "" || len(got) != 2 {
		t.Fatalf("got %d sessions, warning %q, err %v", len(got), warning, err)
	}
	s := got[0]
	want := session.Usage{In: 16, Out: 28, CacheRead: 100, CacheWrite: 7}
	if s.Usage != want {
		t.Errorf("usage = %+v, want %+v (repeated message ids count once)", s.Usage, want)
	}
	if s.Title() != "Login page" || s.LastPrompt != "now add tests" || s.Model != "claude-demo-1" || s.Messages != 2 || s.Branch != "main" {
		t.Errorf("unexpected session: %+v", s)
	}
	if got[1].Kind != session.KindBackground || got[1].Status != session.StatusBlocked || got[1].Title() != "Fix the flaky test" {
		t.Errorf("unexpected background session: %+v", got[1])
	}
}

func TestDiscoverFallsBackToSessionFiles(t *testing.T) {
	p, root := fakeProvider(t, "fail")
	p.alive = func(pid int) bool { return pid == 11 }
	writeFile(t, filepath.Join(root, "sessions", "11.json"), `{"pid":11,"sessionId":"live","cwd":"/work/demo-app","status":"busy"}`)
	writeFile(t, filepath.Join(root, "sessions", "12.json"), `{"pid":12,"sessionId":"dead","cwd":"/work/demo-app"}`)
	writeFile(t, filepath.Join(root, "sessions", "11.abc.key"), `{"pid":11,"sessionId":"secret"}`)
	got, warning, err := p.Discover(context.Background(), false)
	if err != nil || warning == "" || len(got) != 1 || got[0].ID != "live" {
		t.Fatalf("got %+v, warning %q, err %v", got, warning, err)
	}
}

func TestHistorySkipsLiveSessions(t *testing.T) {
	p, root := fakeProvider(t, "agents")
	writeFile(t, filepath.Join(root, "projects", "-work-demo-app", "aaaa-1111.jsonl"), transcript)
	writeFile(t, filepath.Join(root, "projects", "-work-demo-app", "cccc-3333.jsonl"), transcript)
	got, _, err := p.Discover(context.Background(), true)
	if err != nil || len(got) != 3 {
		t.Fatalf("got %d, %v", len(got), err)
	}
	h := got[2]
	if h.ID != "cccc-3333" || h.Kind != session.KindHistory || h.CWD != "/work/demo-app" {
		t.Errorf("unexpected history session: %+v", h)
	}
}

func TestIncrementalRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	cut := strings.Index(transcript, `"now add tests"`) // mid line
	writeFile(t, path, transcript[:cut])
	c := newCache()
	if _, err := c.read(path); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(transcript[cut:])
	_ = f.Close()
	got, err := c.read(path)
	if err != nil {
		t.Fatal(err)
	}
	full, err := newCache().read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.total != full.total || got.Messages != full.Messages || got.LastPrompt != full.LastPrompt {
		t.Errorf("incremental %+v differs from full %+v", got.total, full.total)
	}
	if c.bytesRead != int64(len(transcript)) {
		t.Errorf("read %d bytes, want each byte once (%d)", c.bytesRead, len(transcript))
	}
	// A replaced, shorter file is parsed from scratch.
	writeFile(t, path, `{"type":"ai-title","aiTitle":"Other"}`+"\n")
	got, err = c.read(path)
	if err != nil || got.AITitle != "Other" || got.total.Out != 0 {
		t.Errorf("after truncate: %+v %v", got, err)
	}
}

func TestHugeLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, `{"type":"user","message":{"content":"`+strings.Repeat("x", 3<<20)+`"}}`+"\n")
	got, err := newCache().read(path)
	if err != nil || got.Messages != 1 || len(got.FirstPrompt) != 500 {
		t.Errorf("messages=%d len=%d err=%v", got.Messages, len(got.FirstPrompt), err)
	}
}

func TestTailMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	writeFile(t, path, transcript)
	got, err := tailMessages(path, 10, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, m := range got {
		texts = append(texts, m.Role+":"+m.Text)
	}
	want := []string{"user:add a login page", "assistant:Sure, starting now.", "user:now add tests", "assistant:Tests added."}
	if !slices.Equal(texts, want) {
		t.Errorf("got %q", texts)
	}
	if got, _ = tailMessages(path, 1, 1<<20); len(got) != 1 || got[0].Text != "Tests added." {
		t.Errorf("limit: %+v", got)
	}
	// A tail starting in the middle of a line ignores that line.
	if got, err = tailMessages(path, 10, 200); err != nil || len(got) != 1 {
		t.Errorf("tail: %+v %v", got, err)
	}
}

func TestLocate(t *testing.T) {
	if got := encodeProjectDir("/a/.b_c/d e"); got != "-a--b-c-d-e" {
		t.Errorf("encode: %s", got)
	}
	root := t.TempDir()
	moved := filepath.Join(root, "projects", "elsewhere", "id-1.jsonl")
	writeFile(t, moved, "")
	if got := locate(root, "/work/x", "id-1"); got != moved {
		t.Errorf("fallback: %q", got)
	}
	if got := locate(root, "/work/x", "../../etc/passwd"); got != "" {
		t.Errorf("unsafe id accepted: %q", got)
	}
}

func TestArgv(t *testing.T) {
	p := New(Options{Binary: "claude", Root: t.TempDir()})
	for _, tc := range []struct {
		opts session.NewOpts
		want string
	}{
		{session.NewOpts{}, "claude"},
		{session.NewOpts{Worktree: true}, "claude --worktree"},
		{session.NewOpts{Worktree: true, WorktreeName: "feat"}, "claude --worktree=feat"},
		{session.NewOpts{WorktreeName: "ignored"}, "claude"},
		{session.NewOpts{Name: "n", Background: true, Worktree: true, Prompt: "--do it"}, "claude --name=n --bg --worktree -- --do it"},
	} {
		if got := strings.Join(p.NewArgv(tc.opts), " "); got != tc.want {
			t.Errorf("NewArgv(%+v) = %q, want %q", tc.opts, got, tc.want)
		}
	}
	bg := session.Session{ID: "full", ShortID: "short", Kind: session.KindBackground, Status: session.StatusBusy}
	if a, ok := p.AttachArgv(bg); !ok || strings.Join(a, " ") != "claude attach short" {
		t.Errorf("attach: %v", a)
	}
	if _, ok := p.AttachArgv(session.Session{Kind: session.KindInteractive}); ok {
		t.Error("interactive sessions cannot be attached")
	}
	if got := strings.Join(p.ResumeArgv(bg), " "); got != "claude --resume full" {
		t.Errorf("resume: %s", got)
	}
	if !p.CanStop(session.Session{Kind: session.KindInteractive, PID: 4242}) || !p.CanStop(bg) {
		t.Error("running background and interactive sessions can be stopped")
	}
	if p.CanStop(session.Session{Kind: session.KindInteractive}) || p.CanStop(session.Session{Kind: session.KindHistory, PID: 4242}) {
		t.Error("sessions without a process cannot be stopped")
	}
}

func TestStopRefusesAReusedPID(t *testing.T) {
	p := New(Options{Root: t.TempDir()})
	p.isClaude = func(context.Context, int) bool { return false }
	err := p.Stop(context.Background(), session.Session{Kind: session.KindInteractive, PID: 4242})
	if err == nil || !strings.Contains(err.Error(), "no longer a Claude session") {
		t.Errorf("err = %v", err)
	}
}
