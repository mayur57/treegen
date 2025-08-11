package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// buildStructure builds the tree inside a temp dir and returns relative paths
func buildStructure(t *testing.T, input string, width int) []string {
	t.Helper()
	tmp := t.TempDir()

	lines := strings.Split(strings.TrimRight(input, "\n"), "\n")
	var nodes []Node
	for _, line := range lines {
		depth, name, ok := parseLine(line, width)
		if !ok {
			continue
		}
		nodes = append(nodes, Node{Name: name, Depth: depth})
	}
	// infer dirs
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
	// create
	var stack []string
	for _, n := range nodes {
		name := strings.TrimSuffix(n.Name, "/")
		if n.Depth < len(stack) {
			stack = stack[:n.Depth]
		}
		var fullPath string
		if len(stack) == 0 {
			fullPath = filepath.Join(tmp, name)
		} else {
			parts := append([]string{tmp}, stack...)
			parts = append(parts, name)
			fullPath = filepath.Join(parts...)
		}
		if n.IsDir {
			if err := os.MkdirAll(fullPath, 0755); err != nil {
				t.Fatalf("mkdir %s: %v", fullPath, err)
			}
			stack = append(stack, name)
		} else {
			if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
				t.Fatalf("mkdir parent %s: %v", filepath.Dir(fullPath), err)
			}
			if err := os.WriteFile(fullPath, []byte{}, 0644); err != nil {
				t.Fatalf("create file %s: %v", fullPath, err)
			}
		}
	}
	var results []string
	filepath.Walk(tmp, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			t.Fatalf("walk: %v", err)
		}
		if path == tmp {
			return nil
		}
		rel, _ := filepath.Rel(tmp, path)
		results = append(results, filepath.ToSlash(rel))
		return nil
	})
	return results
}

func checkSameSet(t *testing.T, got, want []string) {
	t.Helper()
	gotMap := map[string]bool{}
	for _, g := range got {
		gotMap[g] = true
	}
	for _, w := range want {
		if !gotMap[w] {
			t.Errorf("missing: %s", w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("extra or missing paths:\n got=%v\n want=%v", got, want)
	}
}

func TestBasicTree(t *testing.T) {
	spec := `
payment-gateway/
├── cmd/
│   ├── api-gateway/
│   │   └── main.go
│   ├── dockerfile
│   └── makefile
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"payment-gateway",
		"payment-gateway/cmd",
		"payment-gateway/cmd/api-gateway",
		"payment-gateway/cmd/api-gateway/main.go",
		"payment-gateway/cmd/dockerfile",
		"payment-gateway/cmd/makefile",
	}
	checkSameSet(t, got, want)
}

func TestMultipleRoots(t *testing.T) {
	spec := `
alpha/
└── file1.txt
beta/
└── file2.txt
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"alpha",
		"alpha/file1.txt",
		"beta",
		"beta/file2.txt",
	}
	checkSameSet(t, got, want)
}

func TestTrailingSlashes(t *testing.T) {
	spec := `
root/
├── dir1/
│   └── file.txt
└── dir2/
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"root",
		"root/dir1",
		"root/dir1/file.txt",
		"root/dir2",
	}
	checkSameSet(t, got, want)
}

func TestFilesWithoutDots(t *testing.T) {
	spec := `
root/
└── LICENSE
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"root",
		"root/LICENSE",
	}
	checkSameSet(t, got, want)
}

func TestSingleFileAtRoot(t *testing.T) {
	spec := `
main.go
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"main.go",
	}
	checkSameSet(t, got, want)
}

func TestEmptyDir(t *testing.T) {
	spec := `
root/
└── emptydir/
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"root",
		"root/emptydir",
	}
	checkSameSet(t, got, want)
}

func TestMixedSymbols(t *testing.T) {
	spec := `
root/
|-- a/
|   |-- b/
|   |   \-- c.txt
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"root",
		"root/a",
		"root/a/b",
		"root/a/b/c.txt",
	}
	checkSameSet(t, got, want)
}

func TestDifferentIndentWidth(t *testing.T) {
	spec := `
root/
  subdir/
    file.txt
`
	got := buildStructure(t, spec, 2) // width=2
	want := []string{
		"root",
		"root/subdir",
		"root/subdir/file.txt",
	}
	checkSameSet(t, got, want)
}

func TestWeirdFileNames(t *testing.T) {
	spec := `
root/
├── -dashfile
├── spaced name.txt
└── multiple.dots.ext
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"root",
		"root/-dashfile",
		"root/spaced name.txt",
		"root/multiple.dots.ext",
	}
	checkSameSet(t, got, want)
}

func TestDeepNesting(t *testing.T) {
	spec := `
a/
└── b/
    └── c/
        └── d/
            └── e.txt
`
	got := buildStructure(t, spec, 4)
	want := []string{
		"a",
		"a/b",
		"a/b/c",
		"a/b/c/d",
		"a/b/c/d/e.txt",
	}
	checkSameSet(t, got, want)
}
