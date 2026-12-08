package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestScanTree(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"project/src", "empty"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range map[string]string{"project/src/main.go": "12345", "notes.txt": "123", "project/zero": ""} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("project", filepath.Join(root, "link")); err != nil {
		if !os.IsPermission(err) {
			t.Fatal(err)
		}
	}

	tree, files, err := scanTree(root, func(path string, err error) {
		t.Errorf("unexpected skip of %q: %v", path, err)
	})
	if err != nil {
		t.Fatal(err)
	}
	if tree.size != 8 || files != 3 || len(tree.children) != 3 {
		t.Fatalf("got %d bytes, %d files, %d top-level entries", tree.size, files, len(tree.children))
	}
	project, notes, empty := tree.children[0], tree.children[1], tree.children[2]
	if project.name != "project" || project.size != 5 || notes.name != "notes.txt" || empty.name != "empty" || !empty.dir {
		t.Fatal("top-level rows should include empty directories and be sorted by recursive size")
	}
	if len(project.children) != 2 || project.children[0].name != "src" || project.children[0].size != 5 {
		t.Fatal("nested directory should include its recursive size")
	}
}

func TestBrowserNavigation(t *testing.T) {
	file := &diskEntry{name: "nested.txt", size: 10}
	folder := &diskEntry{name: "folder", dir: true, size: 10, children: []*diskEntry{file}}
	last := &diskEntry{name: "last.txt", size: 5}
	m := newBrowser(&diskEntry{name: "/scan", dir: true, size: 15, children: []*diskEntry{folder, last}}, 2)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 5})

	if view := m.View().Content; strings.Contains(view, file.name) || !strings.Contains(view, "####################") {
		t.Fatalf("initial view should show bars and keep children hidden: %q", view)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.rows) != 3 || m.rows[m.cursor].entry != folder || !strings.Contains(m.View().Content, file.name) {
		t.Fatal("Enter should reveal children and keep the folder selected")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.rows[m.cursor].entry != file {
		t.Fatal("Down should select the first visible child")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	if m.rows[m.cursor].entry != last || m.top != 1 || !strings.Contains(m.View().Content, last.name) {
		t.Fatal("the view should scroll to keep the last row visible")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	if m.rows[m.cursor].entry != folder || m.top != 0 {
		t.Fatal("Left should select the parent and scroll it into view")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.rows) != 2 || m.rows[m.cursor].entry != folder || strings.Contains(m.View().Content, file.name) {
		t.Fatal("Enter should collapse the selected folder")
	}
}
