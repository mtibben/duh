package main

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"code.cloudfoundry.org/bytefmt"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
)

type diskEntry struct {
	name     string
	size     int64
	dir      bool
	partial  bool
	children []*diskEntry
}

func (e *diskEntry) totalAndSort() {
	for _, child := range e.children {
		child.totalAndSort()
		e.size += child.size
	}
	slices.SortFunc(e.children, func(a, b *diskEntry) int {
		if order := cmp.Compare(b.size, a.size); order != 0 {
			return order
		}
		return cmp.Compare(a.name, b.name)
	})
}

func scanTree(root string, skip func(string, error)) (*diskEntry, int, error) {
	tree := &diskEntry{name: root, dir: true}
	directories := map[string]*diskEntry{root: tree}
	files := 0
	err := walkEntries(root, func(path string, dir bool, size int64) error {
		if path == root {
			return nil
		}
		e := &diskEntry{name: filepath.Base(path), size: size, dir: dir}
		parent := directories[filepath.Dir(path)]
		parent.children = append(parent.children, e)
		if dir {
			directories[path] = e
		} else {
			files++
		}
		return nil
	}, func(path string, err error) {
		if dir := directories[path]; dir != nil {
			dir.partial = true
		}
		skip(path, err)
	})
	if err != nil {
		return nil, 0, err
	}
	tree.totalAndSort()
	return tree, files, nil
}

type treeRow struct {
	entry *diskEntry
	depth int
}

type browserModel struct {
	root          *diskEntry
	files         int
	largest       int64
	expanded      map[*diskEntry]bool
	rows          []treeRow
	cursor        int
	top           int
	width, height int
}

func newBrowser(root *diskEntry, files int) *browserModel {
	m := &browserModel{root: root, files: files, expanded: make(map[*diskEntry]bool)}
	if len(root.children) > 0 {
		m.largest = root.children[0].size
	}
	m.addRows(root.children, 0)
	return m
}

func (m *browserModel) addRows(entries []*diskEntry, depth int) {
	for _, e := range entries {
		m.rows = append(m.rows, treeRow{entry: e, depth: depth})
		if m.expanded[e] {
			m.addRows(e.children, depth+1)
		}
	}
}

func (m *browserModel) rowCapacity() int {
	if m.height >= 4 {
		return m.height - 3 // Path, totals, and key bindings.
	}
	return max(1, m.height)
}

func (m *browserModel) keepCursorVisible() {
	capacity := m.rowCapacity()
	m.top = min(m.top, max(0, len(m.rows)-capacity))
	m.top = max(m.top, m.cursor-capacity+1)
	m.top = min(m.top, m.cursor)
}

func (m *browserModel) Init() tea.Cmd { return nil }

func (m *browserModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		key := msg.String()
		switch key {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "up":
			m.cursor = max(0, m.cursor-1)
		case "down":
			m.cursor = min(max(0, len(m.rows)-1), m.cursor+1)
		case "enter", "left":
			if len(m.rows) == 0 {
				break
			}
			row := m.rows[m.cursor]
			if key == "left" && !m.expanded[row.entry] {
				if row.depth > 0 {
					for m.rows[m.cursor].depth >= row.depth {
						m.cursor--
					}
				}
			} else if row.entry.dir {
				m.expanded[row.entry] = !m.expanded[row.entry]
				m.rows = m.rows[:0]
				m.addRows(m.root.children, 0)
			}
		}
	}
	m.keepCursorVisible()
	return m, nil
}

func terminalLabel(name string) string {
	if !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return strconv.QuoteToGraphic(name)
	}
	return name
}

func (m *browserModel) View() tea.View {
	var lines []string
	if m.height >= 4 {
		lines = append(lines, terminalLabel(m.root.name))
	}
	if len(m.rows) == 0 {
		lines = append(lines, "No files or directories")
	}
	barColumns := min(barWidth, max(0, m.width-28))
	for i := m.top; i < min(len(m.rows), m.top+m.rowCapacity()); i++ {
		row := m.rows[i]
		cursor := " "
		if i == m.cursor {
			cursor = ">"
		}
		marker, name := " ", terminalLabel(row.entry.name)
		if row.entry.dir {
			marker, name = "▸", name+"/"
			if m.expanded[row.entry] {
				marker = "▾"
				if len(row.entry.children) == 0 && !row.entry.partial {
					name += " (empty)"
				}
			}
			if row.entry.partial {
				name += " (incomplete)"
			}
		}
		size := bytefmt.ByteSize(uint64(row.entry.size))
		prefix := fmt.Sprintf("%s %8s  ", cursor, size)
		if barColumns > 0 {
			prefix += fmt.Sprintf("%-*s  ", barColumns, sizeBar(row.entry.size, m.largest, barColumns))
		}
		indent := min(row.depth*2, max(0, m.width-ansi.StringWidth(prefix)-8))
		lines = append(lines, prefix+strings.Repeat(" ", indent)+marker+" "+name)
	}
	if m.height >= 4 {
		lines = append(lines,
			fmt.Sprintf("Total %s · %d files", bytefmt.ByteSize(uint64(m.root.size)), m.files),
			"↑ ↓ Move   Enter Expand/collapse   ← Parent   q Quit",
		)
	}
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, m.width, "…")
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}

func browse(root string) error {
	if !term.IsTerminal(os.Stdin.Fd()) || !term.IsTerminal(os.Stdout.Fd()) {
		return fmt.Errorf("interactive mode requires a terminal")
	}
	fmt.Fprintf(os.Stderr, "Scanning %s…\n", terminalLabel(root))
	tree, files, err := scanTree(root, reportSkipped)
	if err != nil {
		return err
	}
	_, err = tea.NewProgram(newBrowser(tree, files)).Run()
	return err
}
