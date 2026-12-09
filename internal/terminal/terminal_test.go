package terminal

import (
	"context"
	"os/exec"
	"strings"
	"testing"
)

func TestParsePS(t *testing.T) {
	got := parsePS("  101 ttys001\n  102 ??\n 103 pts/4\n 104 ?\nbroken\n")
	if len(got) != 2 || got[101] != "/dev/ttys001" || got[103] != "/dev/pts/4" {
		t.Errorf("%v", got)
	}
}

// The quoted command must reach the shell exactly, whatever the arguments hold.
func TestShellCommandQuoting(t *testing.T) {
	args := []string{"printf", "%s|", "it's", "$(echo pwned)", "a b", "`id`", "; rm -rf x"}
	line := ShellCommand("/", args)
	out, err := exec.Command("sh", "-c", line).Output()
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Join(args[2:], "|") + "|"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
	if strings.ContainsAny(ShellCommand("/", []string{"a\nb\x03"}), "\n\x03") {
		t.Error("control characters must be removed")
	}
}

func TestITermPassesValuesAsArguments(t *testing.T) {
	var script string
	var args []string
	reply := "ok"
	term := &ITerm{Run: func(_ context.Context, s string, a ...string) (string, error) {
		script, args = s, a
		return reply, nil
	}}
	if err := term.Focus(context.Background(), "/dev/ttys009"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(script, "ttys009") || len(args) != 1 || args[0] != "/dev/ttys009" {
		t.Errorf("tty must be an argument: %v", args)
	}
	reply = "missing"
	if term.Focus(context.Background(), "/dev/ttys009") == nil {
		t.Error("a missing tab is an error")
	}
}

func TestDetect(t *testing.T) {
	if Detect("none").Supported() || !Detect("iterm").Supported() {
		t.Error("explicit modes must be honoured")
	}
}
