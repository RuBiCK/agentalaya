package session

import "testing"

func TestTitle(t *testing.T) {
	for _, tc := range []struct {
		s    Session
		want string
	}{
		{Session{Name: "Fix login", AITitle: "other"}, "Fix login"},
		{Session{Name: "demo-app-a6", AITitle: "Add dark mode"}, "Add dark mode"},
		{Session{Name: "demo-app-a6", FirstPrompt: "help me"}, "help me"},
		{Session{Name: "demo-app-a6"}, "demo-app-a6"},
		{Session{ID: "abc"}, "abc"},
	} {
		if got := tc.s.Title(); got != tc.want {
			t.Errorf("Title(%+v) = %q, want %q", tc.s, got, tc.want)
		}
	}
}

func TestCleanRemovesTerminalControl(t *testing.T) {
	in := "a\x1b]52;c;ZXZpbA==\x07b\x1b[2Jc\n\td\x00e\u202ef"
	if got := Clean(in); got != "abc def" {
		t.Errorf("Clean = %q", got)
	}
}
