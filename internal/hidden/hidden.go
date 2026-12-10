// Package hidden remembers which sessions the user removed from the list.
// It only writes agentalaya's own file; Claude's data is never touched.
package hidden

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Set holds hidden session ids and the file they are kept in.
type Set struct {
	path string
	ids  map[string]bool
}

// PathFor places the file next to the configuration file.
func PathFor(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "hidden.txt")
}

// Load reads path. A missing file is an empty set.
func Load(path string) (*Set, error) {
	s := &Set{path: path, ids: map[string]bool{}}
	f, err := os.Open(path) // #nosec G304 -- agentalaya's own file
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if id := strings.TrimSpace(sc.Text()); id != "" {
			s.ids[id] = true
		}
	}
	return s, sc.Err()
}

// Has reports whether id is hidden. A nil set hides nothing.
func (s *Set) Has(id string) bool { return s != nil && s.ids[id] }

// Len is the number of hidden ids.
func (s *Set) Len() int {
	if s == nil {
		return 0
	}
	return len(s.ids)
}

// Add hides id and saves the file.
func (s *Set) Add(id string) error {
	if strings.ContainsAny(id, "\r\n") || strings.TrimSpace(id) == "" {
		return errors.New("invalid session id")
	}
	s.ids[id] = true
	return s.save()
}

// Clear shows every hidden session again.
func (s *Set) Clear() error {
	s.ids = map[string]bool{}
	if err := os.Remove(s.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Set) save() error {
	var b strings.Builder
	for id := range s.ids {
		b.WriteString(id + "\n")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(s.path, []byte(b.String()), 0o600)
}
