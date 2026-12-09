package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMissingFileGivesDefaults(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil || c.Validate() != nil || len(c.Columns) == 0 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestPartialFileKeepsOtherDefaults(t *testing.T) {
	c, err := Load(write(t, "columns: [project, tokens_in]\nrefresh_interval: 5s\npreview:\n  messages: 3\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Columns, []string{"project", "tokens_in"}) || c.RefreshInterval != 5*time.Second ||
		c.Preview.Messages != 3 || !c.Preview.Enabled || c.Preview.Height != 40 {
		t.Errorf("%+v", c)
	}
}

func TestInvalid(t *testing.T) {
	for content, want := range map[string]string{
		"columns: [nope]":          "unknown column",
		"colums: [project]":        "not found",
		"refresh_interval: 1ms":    "refresh_interval",
		"enter: {resume_in: moon}": "resume_in",
		"terminal: vt52":           "terminal",
	} {
		if _, err := Load(write(t, content)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", content, err, want)
		}
	}
}

func TestInitDoesNotOverwrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "config.yaml")
	if err := Init(p); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(p); err != nil {
		t.Fatalf("the generated file must load: %v", err)
	}
	if Init(p) == nil {
		t.Error("second init must fail")
	}
}

func TestSaveColumnsKeepsOtherSettings(t *testing.T) {
	p := write(t, "# my config\nrefresh_interval: 9s\ncolumns: [project]\n")
	if err := SaveColumns(p, []string{"title", "model"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	c, err := Load(p)
	if err != nil || c.RefreshInterval != 9*time.Second || !slices.Equal(c.Columns, []string{"title", "model"}) {
		t.Errorf("%+v %v", c, err)
	}
	if !strings.Contains(string(data), "# my config") {
		t.Errorf("comment lost:\n%s", data)
	}
	fresh := filepath.Join(t.TempDir(), "new.yaml")
	if err := SaveColumns(fresh, []string{"title"}); err != nil {
		t.Fatal(err)
	}
}
