package tui

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/RuBiCK/agentalaya/internal/app"
	"github.com/RuBiCK/agentalaya/internal/config"
	"github.com/RuBiCK/agentalaya/internal/session"
)

type fakeProvider struct{ stopped []string }

func (*fakeProvider) Name() string { return "fake" }
func (*fakeProvider) Discover(context.Context, bool) ([]session.Session, string, error) {
	return nil, "", nil
}
func (*fakeProvider) Preview(context.Context, session.Session, int) ([]session.Message, error) {
	return []session.Message{{Role: "user", Text: "hello there"}, {Role: "assistant", Text: "general kenobi"}}, nil
}
func (*fakeProvider) ResumeArgv(s session.Session) []string { return []string{"agent", "resume", s.ID} }
func (*fakeProvider) AttachArgv(s session.Session) ([]string, bool) {
	return []string{"agent", "attach", s.ShortID}, s.Kind == session.KindBackground
}
func (*fakeProvider) NewArgv(session.NewOpts) []string { return []string{"agent"} }
func (*fakeProvider) CanStop(s session.Session) bool   { return s.Kind != session.KindHistory }
func (f *fakeProvider) Stop(_ context.Context, s session.Session) error {
	f.stopped = append(f.stopped, s.ID)
	return nil
}

type fakeTerm struct {
	focused []string
	opened  [][]string
}

func (*fakeTerm) Name() string    { return "fake" }
func (*fakeTerm) Supported() bool { return true }
func (f *fakeTerm) Focus(_ context.Context, tty string) error {
	f.focused = append(f.focused, tty)
	return nil
}
func (f *fakeTerm) OpenTab(_ context.Context, _ string, argv []string) error {
	f.opened = append(f.opened, argv)
	return nil
}

var now = time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)

type harness struct {
	t    *testing.T
	m    Model
	p    *fakeProvider
	term *fakeTerm
	ran  [][]string
}

func sessions(dir string) []session.Session {
	mk := func(id, project, title string, st session.Status, kind session.Kind) session.Session {
		return session.Session{Provider: "fake", ID: id, ShortID: id, Project: project, Name: title, Status: st,
			Kind: kind, CWD: dir, Root: dir, Branch: "main", LastActivity: now.Add(-time.Minute)}
	}
	a := mk("a", "webshop", "Checkout redesign", session.StatusIdle, session.KindInteractive)
	a.TTY, a.PID = "/dev/ttys001", 1
	b := mk("b", "billing", "Invoice export", session.StatusBlocked, session.KindBackground)
	c := mk("c", "webshop", "Old spike", session.StatusInactive, session.KindHistory)
	return []session.Session{a, b, c}
}

func setup(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, p: &fakeProvider{}, term: &fakeTerm{}}
	m, err := New(Options{Config: config.Default(), ConfigPath: filepath.Join(t.TempDir(), "c.yaml"),
		Collector: app.NewCollector(h.p), Terminal: h.term, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	m.run = func(c *exec.Cmd) tea.Cmd { h.ran = append(h.ran, c.Args); return nil }
	h.m = m
	h.send(tea.WindowSizeMsg{Width: 120, Height: 40})
	h.send(snapshotMsg{sessions: sessions(t.TempDir())})
	return h
}

func (h *harness) send(msg tea.Msg) tea.Cmd {
	next, cmd := h.m.Update(msg)
	h.m = next.(Model)
	return cmd
}

var special = map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "space": tea.KeySpace, "backspace": tea.KeyBackspace}

func (h *harness) press(keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, k := range keys {
		msg := tea.KeyPressMsg{Code: []rune(k)[0], Text: k}
		if code, ok := special[k]; ok {
			msg = tea.KeyPressMsg{Code: code}
			if k == "space" {
				msg.Text = " "
			}
		}
		cmd = h.send(msg)
	}
	return cmd
}

func (h *harness) screen() string { return ansi.Strip(h.m.render()) }

func (h *harness) current() string {
	s, _ := h.m.current()
	return s.ID
}

func TestBlockedSessionsComeFirstAndVimKeysMove(t *testing.T) {
	h := setup(t)
	for _, step := range []struct{ key, want string }{
		{"", "b"}, {"j", "a"}, {"j", "c"}, {"j", "c"}, {"k", "a"}, {"G", "c"}, {"g", "b"},
	} {
		if step.key != "" {
			h.press(step.key)
		}
		if h.current() != step.want {
			t.Fatalf("after %q: on %s, want %s", step.key, h.current(), step.want)
		}
	}
}

func TestScreenShowsSessionsAndPreview(t *testing.T) {
	h := setup(t)
	h.send(h.m.loadPreview()())
	screen := h.screen()
	for _, want := range []string{"agentalaya", "webshop", "billing", "Invoice export", "⎇ main", "hello there", "general kenobi"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
}

func TestEveryScreenFitsTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{40, 10}, {80, 24}, {200, 60}} {
		for _, keys := range [][]string{nil, {"?"}, {"c"}, {"n"}, {"P"}, {"/", "x"}} {
			h := setup(t)
			h.send(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			h.press(keys...)
			lines := strings.Split(h.screen(), "\n")
			if len(lines) != size[1] {
				t.Errorf("%v %v: %d lines", size, keys, len(lines))
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > size[0] {
					t.Errorf("%v %v: line too wide: %q", size, keys, l)
				}
			}
		}
	}
}

func TestFilter(t *testing.T) {
	h := setup(t)
	h.press("/", "i", "n", "v", "enter")
	if len(h.m.rows) != 1 || h.current() != "b" {
		t.Fatalf("rows %d, on %s", len(h.m.rows), h.current())
	}
	h.press("esc")
	if len(h.m.rows) != 3 {
		t.Fatal("esc must clear the filter")
	}
	h.m.filter = "p:webshop s:idle"
	h.m.rebuild()
	if len(h.m.rows) != 1 || h.current() != "a" {
		t.Errorf("field filter: %d rows", len(h.m.rows))
	}
}

func TestTypingInFilterDoesNotTriggerActions(t *testing.T) {
	h := setup(t)
	if cmd := h.press("/", "q"); cmd != nil {
		if _, quit := cmd().(tea.QuitMsg); quit {
			t.Fatal("q typed in the filter must not quit")
		}
	}
	if h.m.filter != "q" {
		t.Errorf("filter %q", h.m.filter)
	}
}

func TestEnterFocusesTheTabOfARunningSession(t *testing.T) {
	h := setup(t)
	h.press("j")
	h.send(h.press("enter")())
	if len(h.term.focused) != 1 || h.term.focused[0] != "/dev/ttys001" || len(h.ran) != 0 {
		t.Errorf("focused %v ran %v", h.term.focused, h.ran)
	}
}

func TestEnterAttachesABackgroundSessionHere(t *testing.T) {
	h := setup(t)
	h.press("enter")
	if len(h.ran) != 1 || strings.Join(h.ran[0], " ") != "agent attach b" {
		t.Errorf("ran %v", h.ran)
	}
}

func TestEnterResumesAPastSessionInATab(t *testing.T) {
	h := setup(t)
	h.press("G")
	h.send(h.press("enter")())
	if len(h.term.opened) != 1 || strings.Join(h.term.opened[0], " ") != "agent resume c" {
		t.Errorf("opened %v", h.term.opened)
	}
}

func TestStopNeedsConfirmation(t *testing.T) {
	h := setup(t)
	h.press("x", "n")
	if len(h.p.stopped) != 0 || h.m.mode != modeNormal {
		t.Fatal("n must cancel")
	}
	h.press("x")
	h.press("y")()
	if len(h.p.stopped) != 1 || h.p.stopped[0] != "b" {
		t.Errorf("stopped %v", h.p.stopped)
	}
	h.press("G", "x")
	if h.m.mode == modeConfirm {
		t.Error("past sessions must not be stoppable")
	}
}

func TestStopClosesAnInteractiveSession(t *testing.T) {
	h := setup(t)
	h.press("j", "x")
	if h.m.mode != modeConfirm {
		t.Fatal("x must ask first")
	}
	h.press("y")()
	if len(h.p.stopped) != 1 || h.p.stopped[0] != "a" {
		t.Errorf("stopped %v", h.p.stopped)
	}
}

func TestCursorFollowsTheSessionAcrossRefreshes(t *testing.T) {
	h := setup(t)
	h.press("j")
	s := sessions(t.TempDir())
	s[0].Status = session.StatusBlocked
	s[1].Status = session.StatusDone
	h.send(snapshotMsg{sessions: s})
	if h.current() != "a" {
		t.Errorf("on %s", h.current())
	}
}

func TestColumnPickerTogglesAndSaves(t *testing.T) {
	h := setup(t)
	h.press("c", "space", "w") // drop the first column and save
	if h.m.cfg.Columns[0] == "status" {
		t.Fatalf("columns %v", h.m.cfg.Columns)
	}
	saved, err := config.Load(h.m.cfgPath)
	if err != nil || len(saved.Columns) != len(config.Default().Columns)-1 {
		t.Errorf("saved %v %v", saved.Columns, err)
	}
}

func TestProjectsViewAndBack(t *testing.T) {
	h := setup(t)
	cmd := h.press("P")
	h.send(cmd())
	if !strings.Contains(h.screen(), "PROJECT") {
		t.Fatal(h.screen())
	}
	h.press("esc")
	if h.m.showProjects {
		t.Error("esc must leave the projects view")
	}
}

func TestCommands(t *testing.T) {
	h := setup(t)
	h.press(":", "s", "o", "r", "t", "space", "p", "r", "o", "j", "e", "c", "t", "enter")
	if h.m.sortBy != "project" || h.current() == "" {
		t.Errorf("sort %s", h.m.sortBy)
	}
	cmd := h.press(":", "q", "enter")
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error(":q must quit")
	}
}

func TestNewSessionForm(t *testing.T) {
	h := setup(t)
	h.press("n")
	if h.m.mode != modeForm || !strings.Contains(h.screen(), "not a git repository") {
		t.Fatal(h.screen())
	}
	h.send(h.press("enter")())
	if len(h.term.opened) != 1 {
		t.Errorf("opened %v", h.term.opened)
	}
}

func TestKeyOverrides(t *testing.T) {
	km, err := newKeymap(map[string][]string{"quit": {"ctrl-q"}, "down": {"e", "k"}})
	if err != nil {
		t.Fatal(err)
	}
	if km.byKey["ctrl+q"] != "quit" || km.byKey["q"] != "" || km.byKey["k"] != "down" || km.byKey["j"] != "" {
		t.Errorf("%v", km.byKey)
	}
	if _, err := newKeymap(map[string][]string{"fly": {"f"}}); err == nil {
		t.Error("unknown action must fail")
	}
	if _, err := newKeymap(map[string][]string{"up": {"z"}, "down": {"z"}}); err == nil {
		t.Error("conflicting overrides must fail")
	}
}

func TestHideRemovesPastSessionsOnly(t *testing.T) {
	h := setup(t)
	n := len(h.m.rows)
	h.press("d") // first row is the blocked background session: still running
	if len(h.m.rows) != n || !h.m.flashIsErr {
		t.Fatal("running sessions must not be hidden")
	}
	h.press("G", "d")
	if len(h.m.rows) != n-1 {
		t.Fatalf("rows = %d, want %d", len(h.m.rows), n-1)
	}
	for _, r := range h.m.rows {
		if r.ID == "c" {
			t.Error("hidden session still listed")
		}
	}
	next, _ := h.m.runCommand("unhide")
	h.m = next.(Model)
	if len(h.m.rows) != n {
		t.Errorf("unhide: rows = %d, want %d", len(h.m.rows), n)
	}
}
