// Package terminal finds and focuses the terminal tab a session runs in.
package terminal

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

// Terminal controls the user's terminal application.
type Terminal interface {
	Name() string
	Supported() bool
	// Focus brings the tab attached to the tty device to the front.
	Focus(ctx context.Context, tty string) error
	// OpenTab runs argv in a new tab, starting in dir.
	OpenTab(ctx context.Context, dir string, argv []string) error
}

// ErrUnsupported is returned when the terminal cannot be controlled.
var ErrUnsupported = errors.New("this terminal cannot be controlled (iTerm2 on macOS is supported)")

// Detect picks an implementation. mode is "auto", "iterm" or "none".
func Detect(mode string) Terminal {
	iterm := mode == "iterm" || (mode == "auto" && runtime.GOOS == "darwin" &&
		(os.Getenv("TERM_PROGRAM") == "iTerm.app" || os.Getenv("LC_TERMINAL") == "iTerm2"))
	if iterm {
		return &ITerm{Run: osascript}
	}
	return None{}
}

// None is used when no supported terminal is detected.
type None struct{}

// Name implements Terminal.
func (None) Name() string { return "none" }

// Supported implements Terminal.
func (None) Supported() bool { return false }

// Focus implements Terminal.
func (None) Focus(context.Context, string) error { return ErrUnsupported }

// OpenTab implements Terminal.
func (None) OpenTab(context.Context, string, []string) error { return ErrUnsupported }

// TTYs maps each pid to its terminal device, e.g. /dev/ttys001.
func TTYs(ctx context.Context, pids []int) map[int]string {
	if len(pids) == 0 {
		return nil
	}
	list := make([]string, len(pids))
	for i, p := range pids {
		list[i] = strconv.Itoa(p)
	}
	// ps exits non-zero if any pid is gone but still prints the others.
	out, _ := exec.CommandContext(ctx, "ps", "-o", "pid=,tty=", "-p", strings.Join(list, ",")).Output() // #nosec G204
	return parsePS(string(out))
}

func parsePS(out string) map[int]string {
	m := map[int]string{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) != 2 || strings.HasPrefix(f[1], "?") {
			continue
		}
		if pid, err := strconv.Atoi(f[0]); err == nil {
			m[pid] = "/dev/" + f[1]
		}
	}
	return m
}
