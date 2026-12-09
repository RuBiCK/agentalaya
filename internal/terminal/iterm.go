package terminal

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// Runner executes an AppleScript with arguments.
type Runner func(ctx context.Context, script string, args ...string) (string, error)

func osascript(ctx context.Context, script string, args ...string) (string, error) {
	cmdArgs := append([]string{"-e", script}, args...)
	out, err := exec.CommandContext(ctx, "osascript", cmdArgs...).CombinedOutput() // #nosec G204
	if err != nil {
		return "", fmt.Errorf("osascript: %s (allow control of iTerm2 in System Settings › Privacy & Security › Automation)",
			strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// Values are passed as argv and never spliced into the script text.
const focusScript = `on run argv
	set target to item 1 of argv
	tell application "iTerm2"
		repeat with w in windows
			repeat with t in tabs of w
				repeat with s in sessions of t
					if tty of s is target then
						select w
						select t
						select s
						activate
						return "ok"
					end if
				end repeat
			end repeat
		end repeat
	end tell
	return "missing"
end run`

const openTabScript = `on run argv
	set cmd to item 1 of argv
	tell application "iTerm2"
		if (count of windows) is 0 then
			create window with default profile
		else
			tell current window to create tab with default profile
		end if
		tell current session of current window to write text cmd
		activate
	end tell
	return "ok"
end run`

// ITerm controls iTerm2 through AppleScript.
type ITerm struct{ Run Runner }

// Name implements Terminal.
func (*ITerm) Name() string { return "iTerm2" }

// Supported implements Terminal.
func (*ITerm) Supported() bool { return true }

// Focus implements Terminal.
func (t *ITerm) Focus(ctx context.Context, tty string) error {
	out, err := t.Run(ctx, focusScript, tty)
	if err != nil {
		return err
	}
	if out != "ok" {
		return errors.New("no iTerm2 tab uses " + tty)
	}
	return nil
}

// OpenTab implements Terminal. The command goes through the user's shell so
// that their aliases and profile apply.
func (t *ITerm) OpenTab(ctx context.Context, dir string, argv []string) error {
	_, err := t.Run(ctx, openTabScript, ShellCommand(dir, argv))
	return err
}

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// ShellCommand builds a safely quoted "cd dir && argv" line. Control
// characters are dropped: typed into a terminal they would act as key presses.
func ShellCommand(dir string, argv []string) string {
	clean := func(s string) string {
		return strings.Map(func(r rune) rune {
			if r < 0x20 || r == 0x7f {
				return ' '
			}
			return r
		}, s)
	}
	parts := make([]string, len(argv))
	for i, a := range argv {
		parts[i] = quote(clean(a))
	}
	return "cd " + quote(clean(dir)) + " && " + strings.Join(parts, " ")
}
