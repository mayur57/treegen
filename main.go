// treegen.go
// Usage: go build -o treegen treegen.go
//
//	./treegen [-width N] [-dry] <spec-file>
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Node struct {
	Name  string
	Depth int
	IsDir bool // inferred
}

// parseLine converts an ASCII-tree line into (depth, name, ok).
// depth = number of indent-groups (each group = width spaces).
func parseLine(line string, indentWidth int) (int, string, bool) {
	line = strings.TrimRight(line, "\r\n")

	// Create a replacer to normalize tree symbols to spaces
	group := strings.Repeat(" ", indentWidth)
	replacer := strings.NewReplacer(
		"│   ", group,
		"|   ", group,
		"│\t", group,
		"├── ", group,
		"└── ", group,
		"├──", group,
		"└──", group,
		"├─ ", group,
		"└─ ", group,
		"├─", group,
		"└─", group,
		"|-- ", group,
		"\\-- ", group,
		"|--", group,
		"\\--", group,
	)

	// Normalize the line by replacing tree symbols with spaces
	normalized := replacer.Replace(line)

	// Count leading spaces for depth
	trimmed := strings.TrimLeft(normalized, " ")
	depth := (len(normalized) - len(trimmed)) / indentWidth

	// Extract the name by removing connector symbols
	connectorTokens := []string{
		"├── ", "└── ", "|-- ", "\\-- ", "╰── ", "╠══ ", "╚══ ",
		"├──", "└──", "|--", "\\--", "╰──", "╠══", "╚══",
	}

	for _, tok := range connectorTokens {
		if strings.Contains(line, tok) {
			parts := strings.Split(line, tok)
			if len(parts) > 1 {
				name := strings.TrimSpace(parts[1])
				if name == "" {
					return 0, "", false
				}
				return depth, name, true
			}
		}
	}

	// If no connector found, just trim spaces
	name := strings.TrimSpace(line)
	if name == "" {
		return 0, "", false
	}
	return depth, name, true
}

func main() {
	width := flag.Int("width", 4, "columns per indent level (default 4)")
	dry := flag.Bool("dry", false, "dry run (do not create anything)")
	flag.Parse()

	if flag.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "usage: treegen [-width N] [-dry] <spec-file>")
		os.Exit(2)
	}
	specPath := flag.Arg(0)

	f, err := os.Open(specPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error opening %s: %v\n", specPath, err)
		os.Exit(1)
	}
	defer f.Close()

	// Read and parse lines
	var nodes []Node
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		depth, name, ok := parseLine(line, *width)
		if !ok {
			continue
		}
		nodes = append(nodes, Node{Name: name, Depth: depth, IsDir: false})
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "read error: %v\n", err)
		os.Exit(1)
	}

	// Infer directories:
	// - explicit trailing slash => dir
	// - or next node has greater depth => dir
	for i := range nodes {
		if strings.HasSuffix(nodes[i].Name, "/") {
			nodes[i].IsDir = true
			nodes[i].Name = strings.TrimSuffix(nodes[i].Name, "/")
			continue
		}
		if i+1 < len(nodes) && nodes[i+1].Depth > nodes[i].Depth {
			nodes[i].IsDir = true
		}
	}

	// Create filesystem items using a stack of directory names
	var stack []string // stack length == current depth (number of nested dirs)
	for _, n := range nodes {
		// Trim any trailing slash that remained
		name := strings.TrimSuffix(n.Name, "/")

		// Adjust stack to match node depth
		if n.Depth < len(stack) {
			stack = stack[:n.Depth]
		}

		// Build full path: join stack + name
		var fullPath string
		if len(stack) == 0 {
			fullPath = filepath.FromSlash(name)
		} else {
			parts := append([]string{}, stack...)
			parts = append(parts, name)
			fullPath = filepath.Join(parts...)
		}

		if n.IsDir {
			if *dry {
				fmt.Printf("[dry] mkdir -p %s\n", fullPath)
			} else {
				if err := os.MkdirAll(fullPath, 0755); err != nil {
					fmt.Fprintf(os.Stderr, "mkdir %s: %v\n", fullPath, err)
					os.Exit(1)
				}
				fmt.Printf("dir : %s\n", fullPath)
			}
			// push this dir onto stack for its children
			stack = append(stack, name)
		} else {
			// Ensure parent exists
			parent := filepath.Dir(fullPath)
			if parent != "." && parent != "" {
				if *dry {
					fmt.Printf("[dry] mkdir -p %s\n", parent)
				} else {
					if err := os.MkdirAll(parent, 0755); err != nil {
						fmt.Fprintf(os.Stderr, "mkdir %s: %v\n", parent, err)
						os.Exit(1)
					}
				}
			}
			if *dry {
				fmt.Printf("[dry] touch %s\n", fullPath)
			} else {
				// Create file only if it does not exist
				fh, err := os.OpenFile(fullPath, os.O_CREATE|os.O_EXCL, 0644)
				if err != nil {
					if os.IsExist(err) {
						fmt.Printf("exists: %s\n", fullPath)
						continue
					}
					fmt.Fprintf(os.Stderr, "create %s: %v\n", fullPath, err)
					os.Exit(1)
				}
				_ = fh.Close()
				fmt.Printf("file: %s\n", fullPath)
			}
		}
	}
}
