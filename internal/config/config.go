// Package config loads and saves agentalaya's own settings file.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/RuBiCK/agentalaya/internal/columns"
)

// Config is the user configuration.
type Config struct {
	RefreshInterval time.Duration       `yaml:"refresh_interval"`
	Columns         []string            `yaml:"columns"`
	Sort            Sort                `yaml:"sort"`
	Preview         Preview             `yaml:"preview"`
	History         History             `yaml:"history"`
	Enter           Enter               `yaml:"enter"`
	NewSession      NewSession          `yaml:"new_session"`
	Claude          Claude              `yaml:"claude"`
	Terminal        string              `yaml:"terminal"`
	Keys            map[string][]string `yaml:"keys"`
}

// Sort selects the table order.
type Sort struct {
	By      string `yaml:"by"`
	Reverse bool   `yaml:"reverse"`
}

// Preview configures the pane under the table.
type Preview struct {
	Enabled  bool `yaml:"enabled"`
	Height   int  `yaml:"height_percent"`
	Messages int  `yaml:"messages"`
}

// History bounds the list of past sessions.
type History struct {
	Days  int `yaml:"days"`
	Limit int `yaml:"limit"`
}

// Enter configures what pressing enter does.
type Enter struct {
	ResumeIn string `yaml:"resume_in"` // auto, tab or here
}

// NewSession holds defaults of the new session form.
type NewSession struct {
	Worktree bool   `yaml:"worktree"`
	Where    string `yaml:"where"` // auto, tab, here or background
}

// Claude configures the Claude Code adapter.
type Claude struct {
	Binary string `yaml:"binary"`
}

// Default returns the built-in configuration.
func Default() Config {
	return Config{
		RefreshInterval: 2 * time.Second,
		Columns:         []string{"status", "project", "branch", "title", "last_prompt", "model", "tokens_out", "activity"},
		Sort:            Sort{By: "status"},
		Preview:         Preview{Enabled: true, Height: 40, Messages: 8},
		History:         History{Days: 7, Limit: 200},
		Enter:           Enter{ResumeIn: "auto"},
		NewSession:      NewSession{Where: "auto"},
		Terminal:        "auto",
		Keys:            map[string][]string{},
	}
}

// Path is where the configuration lives.
func Path() string {
	if p := os.Getenv("AGENTALAYA_CONFIG"); p != "" {
		return p
	}
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "agentalaya.yaml"
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "agentalaya", "config.yaml")
}

// Load reads path on top of the defaults. A missing file is not an error.
func Load(path string) (Config, error) {
	c := Default()
	data, err := os.ReadFile(path) // #nosec G304 -- user chosen config path
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Validate rejects settings the program cannot honour.
func (c Config) Validate() error {
	valid := strings.Join(columns.IDs(), ", ")
	if len(c.Columns) == 0 {
		return errors.New("columns must not be empty")
	}
	for _, id := range append(slices.Clone(c.Columns), c.Sort.By) {
		if _, ok := columns.Get(id); !ok {
			return fmt.Errorf("unknown column %q (valid: %s)", id, valid)
		}
	}
	if c.RefreshInterval < 500*time.Millisecond {
		return errors.New("refresh_interval must be at least 500ms")
	}
	if c.Preview.Height < 10 || c.Preview.Height > 80 {
		return errors.New("preview.height_percent must be between 10 and 80")
	}
	if !slices.Contains([]string{"auto", "tab", "here"}, c.Enter.ResumeIn) {
		return errors.New("enter.resume_in must be auto, tab or here")
	}
	if !slices.Contains([]string{"auto", "tab", "here", "background"}, c.NewSession.Where) {
		return errors.New("new_session.where must be auto, tab, here or background")
	}
	if !slices.Contains([]string{"auto", "iterm", "none"}, c.Terminal) {
		return errors.New("terminal must be auto, iterm or none")
	}
	return nil
}

// Marshal renders the configuration as YAML.
func (c Config) Marshal() ([]byte, error) { return yaml.Marshal(c) }

// Init writes the defaults to path, refusing to overwrite an existing file.
func Init(path string) error {
	data, err := Default().Marshal()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304
	if err != nil {
		return err
	}
	_, werr := f.Write(data)
	return errors.Join(werr, f.Close())
}

// SaveColumns stores the column selection, keeping every other setting and
// comment of the existing file.
func SaveColumns(path string, cols []string) error {
	var doc yaml.Node
	data, err := os.ReadFile(path) // #nosec G304
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}
	if len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("%s: not a YAML mapping", path)
	}
	var value yaml.Node
	if err := value.Encode(cols); err != nil {
		return err
	}
	value.Style = yaml.FlowStyle
	found := false
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "columns" {
			root.Content[i+1] = &value
			found = true
		}
	}
	if !found {
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "columns"}, &value)
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o600)
}
