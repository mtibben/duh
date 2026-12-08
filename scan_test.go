package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanSkipsUnreadableDirectory(t *testing.T) {
	root := t.TempDir()
	blocked := filepath.Join(root, "a-blocked")
	readable := filepath.Join(root, "z-readable")
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blocked, "hidden"), []byte("hidden"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readable, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(blocked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(blocked, 0o700); err != nil {
			t.Error(err)
		}
	})
	if _, err := os.ReadDir(blocked); !errors.Is(err, fs.ErrPermission) {
		t.Skip("the filesystem or test user does not enforce the directory permissions")
	}

	var skipped []string
	tree, files, err := scanTree(root, func(path string, err error) {
		skipped = append(skipped, path)
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("skip error = %v, want permission denied", err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(skipped, []string{blocked}) || files != 1 || tree.size != 2 {
		t.Fatalf("skipped %v, counted %d files and %d bytes", skipped, files, tree.size)
	}
	if len(tree.children) != 2 || tree.children[0].name != "z-readable" || !tree.children[1].partial {
		t.Fatal("expected the readable file and a directory marked incomplete")
	}
	_, _, err = scanTree(blocked, func(path string, err error) {
		t.Errorf("target directory was reported as a skip: %q: %v", path, err)
	})
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("scan of unreadable root: %v, want permission denied", err)
	}
}
