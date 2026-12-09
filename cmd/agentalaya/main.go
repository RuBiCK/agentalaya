// Command agentalaya is a terminal dashboard for AI coding agent sessions.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/RuBiCK/agentalaya/internal/app"
	"github.com/RuBiCK/agentalaya/internal/columns"
	"github.com/RuBiCK/agentalaya/internal/config"
	"github.com/RuBiCK/agentalaya/internal/provider/claude"
	"github.com/RuBiCK/agentalaya/internal/session"
	"github.com/RuBiCK/agentalaya/internal/terminal"
	"github.com/RuBiCK/agentalaya/internal/tui"
)

// version is set by the release build.
var version = "dev"

const usage = `agentalaya - see and jump between your AI coding agent sessions

Usage:
  agentalaya                 open the dashboard
  agentalaya ls [flags]      print the sessions
      --all                  include past sessions
      --json                 machine readable output
  agentalaya config path     show where the config file lives
  agentalaya config init     write a config file with the defaults
  agentalaya columns         list the available columns
  agentalaya version         print the version
`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "agentalaya:", err)
		os.Exit(1)
	}
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

func run(args []string, out io.Writer) error {
	cmd := ""
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	switch cmd {
	case "version", "--version", "-v":
		_, err := fmt.Fprintln(out, "agentalaya", buildVersion())
		return err
	case "help", "--help", "-h":
		_, err := fmt.Fprint(out, usage)
		return err
	case "columns":
		w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		for _, c := range columns.All() {
			_, _ = fmt.Fprintf(w, "%s\t%s\n", c.ID, c.Help)
		}
		return w.Flush()
	case "config":
		return configCmd(args, out)
	case "", "ls":
	default:
		return fmt.Errorf("unknown command %q\n\n%s", cmd, usage)
	}

	path := config.Path()
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	collector := app.NewCollector(claude.New(claude.Options{
		Binary: cfg.Claude.Binary, HistoryDays: cfg.History.Days, HistoryLimit: cfg.History.Limit,
	}))
	if cmd == "ls" {
		return list(args, out, cfg, collector)
	}
	model, err := tui.New(tui.Options{
		Config: cfg, ConfigPath: path, Collector: collector, Terminal: terminal.Detect(cfg.Terminal),
	})
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(model).Run()
	return err
}

func configCmd(args []string, out io.Writer) error {
	path := config.Path()
	switch strings.Join(args, " ") {
	case "path":
		_, err := fmt.Fprintln(out, path)
		return err
	case "init":
		if err := config.Init(path); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "wrote", path)
		return err
	}
	return fmt.Errorf("usage: agentalaya config path|init")
}

func list(args []string, out io.Writer, cfg config.Config, collector *app.Collector) error {
	fs := flag.NewFlagSet("ls", flag.ContinueOnError)
	all := fs.Bool("all", false, "include past sessions")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	sessions, warning, err := collector.Collect(ctx, *all)
	if err != nil {
		return err
	}
	if warning != "" {
		fmt.Fprintln(os.Stderr, "warning:", warning)
	}
	if col, ok := columns.Get(cfg.Sort.By); ok {
		slices.SortStableFunc(sessions, col.Compare)
		if cfg.Sort.Reverse {
			slices.Reverse(sessions)
		}
	}
	if *asJSON {
		if sessions == nil {
			sessions = []session.Session{}
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(sessions)
	}
	return printTable(out, sessions, cfg.Columns, time.Now())
}

func printTable(out io.Writer, sessions []session.Session, ids []string, now time.Time) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	var cols []columns.Column
	var head []string
	for _, id := range ids {
		if c, ok := columns.Get(id); ok {
			cols = append(cols, c)
			head = append(head, c.Header)
		}
	}
	_, _ = fmt.Fprintln(w, strings.Join(head, "\t"))
	for _, s := range sessions {
		cells := make([]string, len(cols))
		for i, c := range cols {
			cells[i] = c.Value(s, now)
			if r := []rune(cells[i]); len(r) > 48 {
				cells[i] = string(r[:47]) + "…"
			}
		}
		_, _ = fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	return w.Flush()
}
