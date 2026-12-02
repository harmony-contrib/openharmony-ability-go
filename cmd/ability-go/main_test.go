package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestABIForArch(t *testing.T) {
	if got, err := abiForArch("arm64"); err != nil || got != "arm64-v8a" {
		t.Fatalf("arm64 -> (%q, %v)", got, err)
	}
	if got, err := abiForArch("amd64"); err != nil || got != "x86_64" {
		t.Fatalf("amd64 -> (%q, %v)", got, err)
	}
	if _, err := abiForArch("mips"); err == nil {
		t.Fatal("expected error for unsupported arch")
	}
}

func TestBuildCGOCFlagsAndHeaderHash(t *testing.T) {
	root := t.TempDir()
	hdrDir := filepath.Join(root, "ability", "include")
	if err := os.MkdirAll(hdrDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hdrDir, "oh_ability.h"), []byte("/* v1 */\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	flags1, err := buildCGOCFlags(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(flags1, "-I"+hdrDir) || !strings.Contains(flags1, "-DABILITY_GO_ABI_") {
		t.Fatalf("unexpected flags: %s", flags1)
	}
	if err := os.WriteFile(filepath.Join(hdrDir, "oh_ability.h"), []byte("/* v2 */\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	flags2, err := buildCGOCFlags(root)
	if err != nil {
		t.Fatal(err)
	}
	if flags1 == flags2 {
		t.Fatal("expected ABI hash to change when header content changes")
	}
}

func TestWithEnvOverridesKeys(t *testing.T) {
	got := withEnv([]string{"A=1", "B=2"}, map[string]string{"B": "3", "C": "4"})
	joined := strings.Join(got, ";")
	if !strings.Contains(joined, "A=1") || !strings.Contains(joined, "B=3") || !strings.Contains(joined, "C=4") || strings.Contains(joined, "B=2") {
		t.Fatalf("unexpected env: %v", got)
	}
}
