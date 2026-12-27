package providers

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmptyKeepsTheFolder(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "codex")

	empty(folder)

	if err := os.MkdirAll(filepath.Join(folder, "sessions", "2026"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	before, err := os.Stat(folder)
	if err != nil {
		t.Fatal(err)
	}

	empty(folder)

	after, err := os.Stat(folder)
	if err != nil || !os.SameFile(before, after) {
		t.Fatalf("the folder was removed or replaced: %v", err)
	}
	if left, _ := os.ReadDir(folder); len(left) != 0 {
		t.Errorf("the folder still has %d entries", len(left))
	}
}
