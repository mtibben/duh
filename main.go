package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"code.cloudfoundry.org/bytefmt"
	"github.com/charmbracelet/x/term"
	terminal "github.com/wayneashleyberry/terminal-dimensions"
)

const (
	ansiClearLine = "\033[2K"
	ansiClearDown = "\033[J"
	ansiCursorUp  = "\033[%dA"
	barWidth      = 20
)

type entry struct {
	name string
	size int64
}

type histogram struct {
	sizes map[string]int64
	size  int64
	files int
	lines int
}

func sizeBar(size, largest int64, columns int) string {
	if largest == 0 {
		return ""
	}
	width := math.Ceil(float64(size) / float64(largest) * float64(columns))
	return strings.Repeat("#", int(width))
}

func (h *histogram) print() {
	entries := make([]entry, 0, len(h.sizes))
	var largest int64
	for name, size := range h.sizes {
		entries = append(entries, entry{name: name, size: size})
		largest = max(largest, size)
	}
	slices.SortFunc(entries, func(a, b entry) int {
		if order := cmp.Compare(a.size, b.size); order != 0 {
			return order
		}
		return cmp.Compare(a.name, b.name)
	})

	if height, err := terminal.Height(); err == nil && height > 0 {
		visible := max(0, int(height)-3)
		entries = entries[max(0, len(entries)-visible):]
	}

	if h.lines > 0 {
		fmt.Printf(ansiCursorUp, h.lines)
	}
	for _, e := range entries {
		fmt.Printf("%s%21s %8s   %s\n", ansiClearLine, sizeBar(e.size, largest, barWidth), bytefmt.ByteSize(uint64(e.size)), e.name)
	}
	fmt.Printf("%s%21s %8s   (%d files)\n", ansiClearLine, "TOTAL:", bytefmt.ByteSize(uint64(h.size)), h.files)
	h.lines = len(entries) + 1
}

func (h *histogram) addFile(root, path string, size int64) error {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	name, _, _ := strings.Cut(rel, string(filepath.Separator))
	h.sizes[name] += size
	h.size += size
	h.files++
	return nil
}

func walkEntries(root string, visit func(path string, dir bool, size int64) error, skip func(string, error)) error {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			skip(path, err)
			return nil
		}
		if entry.IsDir() {
			return visit(path, true, 0)
		}
		if path == root {
			return errors.New("not a directory")
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			skip(path, err)
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return visit(path, false, info.Size())
	})
	if err != nil {
		return fmt.Errorf("scan %q: %w", root, err)
	}
	return nil
}

func reportSkipped(path string, err error) {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	fmt.Fprintf(os.Stderr, "skipped %q: %s\n", path, terminalLabel(err.Error()))
}

func sharedOutputTerminal() bool {
	if !term.IsTerminal(os.Stdout.Fd()) || !term.IsTerminal(os.Stderr.Fd()) {
		return false
	}
	out, outErr := os.Stdout.Stat()
	stderr, stderrErr := os.Stderr.Stat()
	return outErr == nil && stderrErr == nil && os.SameFile(out, stderr)
}

func scan(root string) error {
	h := histogram{sizes: make(map[string]int64)}
	sharedTerminal := sharedOutputTerminal()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	err := walkEntries(root, func(path string, dir bool, size int64) error {
		if !dir {
			if err := h.addFile(root, path, size); err != nil {
				return err
			}
		}
		select {
		case <-ticker.C:
			h.print()
		default:
		}
		return nil
	}, func(path string, err error) {
		// Clear the live rows so the warning stays above the next histogram.
		if sharedTerminal && h.lines > 0 {
			fmt.Printf(ansiCursorUp+ansiClearDown, h.lines)
			h.lines = 0
		}
		reportSkipped(path, err)
	})
	if err != nil {
		return err
	}
	h.print()
	return nil
}

func run(path string, interactive bool) error {
	if path == "" {
		path = "."
	}
	root, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(root)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%q is not a directory", root)
	}
	if interactive {
		return browse(root)
	}
	return scan(root)
}

func main() {
	interactive := flag.Bool("i", false, "browse an interactive histogram")
	flag.Parse()
	if err := run(flag.Arg(0), *interactive); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
