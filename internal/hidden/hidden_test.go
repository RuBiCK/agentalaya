package hidden

import (
	"path/filepath"
	"testing"
)

func TestAddPersistsAndClearRestores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "hidden.txt")
	s, err := Load(path)
	if err != nil || s.Len() != 0 {
		t.Fatalf("empty load: %v %d", err, s.Len())
	}
	if err := s.Add("abc"); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil || !again.Has("abc") || again.Has("xyz") {
		t.Fatalf("reload: %v", err)
	}
	if err := again.Clear(); err != nil || again.Len() != 0 {
		t.Fatalf("clear: %v", err)
	}
	if got, _ := Load(path); got.Len() != 0 {
		t.Error("clear must remove the file")
	}
	if err := s.Add("a\nb"); err == nil {
		t.Error("ids with newlines must be refused")
	}
}

func TestNilSetHidesNothing(t *testing.T) {
	var s *Set
	if s.Has("x") || s.Len() != 0 {
		t.Error("nil set must be empty")
	}
}
