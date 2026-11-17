package filewatch

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceFile(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	replacement := filepath.Join(dir, "replacement.txt")

	if err := os.WriteFile(target, []byte("old"), 0640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(replacement, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}

	if err := ReplaceFile(target, replacement); err != nil {
		t.Fatalf("ReplaceFile failed: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "new" {
		t.Fatalf("target contents = %q, %v; want %q", got, err, "new")
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0640 {
		t.Fatalf("target mode = %o; want 640", info.Mode().Perm())
	}
	if _, err := os.Stat(replacement); !os.IsNotExist(err) {
		t.Fatalf("replacement still exists: %v", err)
	}

	// Missing target should still succeed by renaming replacement into place.
	missing := filepath.Join(dir, "fresh.txt")
	freshRepl := filepath.Join(dir, "fresh.tmp")
	if err := os.WriteFile(freshRepl, []byte("fresh"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ReplaceFile(missing, freshRepl); err != nil {
		t.Fatalf("ReplaceFile missing target failed: %v", err)
	}
	got, err = os.ReadFile(missing)
	if err != nil || string(got) != "fresh" {
		t.Fatalf("fresh contents = %q, %v; want %q", got, err, "fresh")
	}
}
