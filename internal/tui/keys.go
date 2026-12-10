package tui

import (
	"fmt"
	"slices"
	"strings"
)

type binding struct {
	action string
	keys   []string
	help   string
}

// defaultBindings is also the order of the help screen.
func defaultBindings() []binding {
	return []binding{
		{"down", []string{"j", "down"}, "move down"},
		{"up", []string{"k", "up"}, "move up"},
		{"top", []string{"g", "home"}, "go to top"},
		{"bottom", []string{"G", "end"}, "go to bottom"},
		{"half_down", []string{"ctrl+d", "pgdown"}, "half page down"},
		{"half_up", []string{"ctrl+u", "pgup"}, "half page up"},
		{"enter", []string{"enter", "l"}, "go into the session"},
		{"open_tab", []string{"o"}, "open the session in a new tab"},
		{"new", []string{"n"}, "new session (with or without worktree)"},
		{"stop", []string{"x", "ctrl+k"}, "stop (close) a running session"},
		{"hide", []string{"d"}, "hide a finished or past session from the list (:unhide restores)"},
		{"filter", []string{"/"}, "filter (p:project b:branch s:status)"},
		{"back", []string{"esc", "h"}, "clear filter / go back"},
		{"sort", []string{"s"}, "sort by next column"},
		{"reverse", []string{"S"}, "reverse the sort"},
		{"history", []string{"a"}, "show or hide past sessions"},
		{"projects", []string{"P"}, "projects and branches view"},
		{"columns", []string{"c"}, "choose columns"},
		{"preview", []string{"p"}, "show or hide the preview"},
		{"preview_up", []string{"K"}, "scroll preview up"},
		{"preview_down", []string{"J"}, "scroll preview down"},
		{"yank", []string{"y"}, "copy the session id"},
		{"refresh", []string{"r", "ctrl+r"}, "refresh now"},
		{"command", []string{":"}, "command (:sessions :projects :sort :cols :unhide :q)"},
		{"help", []string{"?"}, "this help"},
		{"quit", []string{"q"}, "quit"},
	}
}

type keymap struct {
	bindings []binding
	byKey    map[string]string
}

// newKeymap applies user overrides. An override replaces all keys of an action
// and takes those keys away from any other action.
func newKeymap(overrides map[string][]string) (keymap, error) {
	b := defaultBindings()
	names := make([]string, len(b))
	for i := range b {
		names[i] = b[i].action
	}
	claimed := map[string]string{}
	for action, keys := range overrides {
		i := slices.Index(names, action)
		if i < 0 {
			return keymap{}, fmt.Errorf("unknown key action %q (valid: %s)", action, strings.Join(names, ", "))
		}
		norm := make([]string, len(keys))
		for j, k := range keys {
			norm[j] = strings.Replace(k, "ctrl-", "ctrl+", 1)
			if other, ok := claimed[norm[j]]; ok {
				return keymap{}, fmt.Errorf("key %q is bound to both %q and %q", norm[j], other, action)
			}
			claimed[norm[j]] = action
		}
		b[i].keys = norm
	}
	km := keymap{byKey: map[string]string{}}
	for i := range b {
		b[i].keys = slices.DeleteFunc(b[i].keys, func(k string) bool {
			owner, ok := claimed[k]
			return ok && owner != b[i].action
		})
		for _, k := range b[i].keys {
			km.byKey[k] = b[i].action
		}
	}
	km.bindings = b
	return km, nil
}

func (k keymap) label(action string) string {
	for _, b := range k.bindings {
		if b.action == action && len(b.keys) > 0 {
			return b.keys[0]
		}
	}
	return "-"
}
