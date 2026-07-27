package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsMacOSJunk(t *testing.T) {
	t.Parallel()

	cases := map[string]bool{
		"._report.txt":    true,
		".DS_Store":       true,
		".TemporaryItems": true,
		".Spotlight-V100": true,
		".fseventsd":      true,
		".Trash":          true,
		"report.txt":      false,
		"._":              true,
		"notes":           false,
	}

	for name, want := range cases {
		if got := isMacOSJunk(name); got != want {
			t.Fatalf("isMacOSJunk(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestCollectEntriesSortsDeepestFirst(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustMkdirAll(t, root, "a/b")
	mustWriteFile(t, root, "a/file.txt")
	mustWriteFile(t, root, "a/b/file.txt")

	entries, _, err := collectEntries(root, false)
	if err != nil {
		t.Fatalf("collectEntries: %v", err)
	}
	if len(entries) != 4 {
		t.Fatalf("len(entries) = %d, want 4", len(entries))
	}
	if entries[0].depth < entries[len(entries)-1].depth {
		t.Fatalf("entries not sorted deepest first: first=%d last=%d", entries[0].depth, entries[len(entries)-1].depth)
	}
}

func TestCollectEntriesDoesNotDescendIntoJunkDirectory(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustMkdirAll(t, root, ".Spotlight-V100/index")
	mustWriteFile(t, root, ".Spotlight-V100/index/data")

	entries, _, err := collectEntries(root, false)
	if err != nil {
		t.Fatalf("collectEntries: %v", err)
	}
	if len(entries) != 1 || filepath.Base(entries[0].path) != ".Spotlight-V100" {
		t.Fatalf("entries = %#v, want only .Spotlight-V100", entries)
	}
}

func TestMakeTempRenamePath(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	source := filepath.Join(root, "sample.txt")
	mustWriteFile(t, root, "sample.txt")

	tempPath, err := makeTempRenamePath(source)
	if err != nil {
		t.Fatalf("makeTempRenamePath: %v", err)
	}
	if filepath.Dir(tempPath) != root {
		t.Fatalf("temp dir = %s, want %s", filepath.Dir(tempPath), root)
	}
	if tempPath == source {
		t.Fatalf("temp path must differ from source")
	}
}

func TestDirectoryContainsExactName(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mustWriteFile(t, root, "report.txt")

	found, err := directoryContainsExactName(root, "report.txt")
	if err != nil {
		t.Fatalf("directoryContainsExactName: %v", err)
	}
	if !found {
		t.Fatal("expected exact name to be found")
	}
}

func mustMkdirAll(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, rel), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", rel, err)
	}
}

func mustWriteFile(t *testing.T, root, rel string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}
