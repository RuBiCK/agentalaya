package columns

import (
	"testing"
	"time"

	"github.com/RuBiCK/agentalaya/internal/session"
)

func TestFormat(t *testing.T) {
	for n, want := range map[int64]string{0: "-", 950: "950", 1200: "1.2k", 999_999: "1.0M", 3_400_000: "3.4M"} {
		if got := Tokens(n); got != want {
			t.Errorf("Tokens(%d) = %s, want %s", n, got, want)
		}
	}
	for d, want := range map[time.Duration]string{
		45 * time.Second: "45s", 3 * time.Minute: "3m", 2*time.Hour + 5*time.Minute: "2h05m", 96 * time.Hour: "4d", -time.Second: "0s",
	} {
		if got := Duration(d); got != want {
			t.Errorf("Duration(%s) = %s, want %s", d, got, want)
		}
	}
}

func TestEveryColumnHandlesAnEmptySession(t *testing.T) {
	for _, c := range All() {
		_ = c.Value(session.Session{}, time.Now())
		_ = c.Compare(session.Session{}, session.Session{})
		if c.Help == "" || c.Header == "" || c.Width <= 0 {
			t.Errorf("column %s is incomplete", c.ID)
		}
	}
}

func TestLayoutFitsWidth(t *testing.T) {
	for _, width := range []int{20, 60, 100, 250} {
		cols, widths := Layout(IDs(), width)
		total := 2 * (len(cols) - 1)
		for _, w := range widths {
			total += w
		}
		if len(cols) == 0 || total > width {
			t.Errorf("width %d: %d columns use %d", width, len(cols), total)
		}
	}
}
