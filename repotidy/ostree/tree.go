package ostree

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// SimpleTree represents a simple tree implementation for file systems
type SimpleTree struct {
	root        string
	exclusions  map[string]bool
	maxEntries  int  // Maximum number of entries before auto-exclusion
	autoExclude bool // Whether to enable auto-exclusion based on entry count
}

// FS implements basic filesystem operations
type FS struct{}

// Stat returns file information for the given path
func (f *FS) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(name)
}

// ReadDir reads the directory named by dirname and returns a list of directory entries.
func (f *FS) ReadDir(dirname string) ([]fs.DirEntry, error) {
	return os.ReadDir(dirname)
}

// New creates a new SimpleTree rooted at the given directory
func New(root string) *SimpleTree {
	return &SimpleTree{
		root: root,
		exclusions: map[string]bool{
			".git":         true,
			"node_modules": true,
			"target":       true,
			".venv":        true,
		},
		maxEntries:  255,  // Default threshold for auto-exclusion
		autoExclude: true, // Enable auto-exclusion by default
	}
}

// NewWithExclusions creates a new SimpleTree with custom exclusions
func NewWithExclusions(root string, exclusions []string) *SimpleTree {
	exclusionMap := make(map[string]bool)
	for _, dir := range exclusions {
		exclusionMap[dir] = true
	}

	return &SimpleTree{
		root:        root,
		exclusions:  exclusionMap,
		maxEntries:  255,  // Default threshold for auto-exclusion
		autoExclude: true, // Enable auto-exclusion by default
	}
}

// NewWithCustomThreshold creates a new SimpleTree with a custom entry count threshold
func NewWithCustomThreshold(root string, maxEntries int) *SimpleTree {
	return &SimpleTree{
		root: root,
		exclusions: map[string]bool{
			".git":         true,
			"node_modules": true,
			"target":       true,
		},
		maxEntries:  maxEntries,
		autoExclude: true,
	}
}

// NewWithExclusionsAndThreshold creates a new SimpleTree with custom exclusions and entry threshold
func NewWithExclusionsAndThreshold(root string, exclusions []string, maxEntries int) *SimpleTree {
	exclusionMap := make(map[string]bool)
	for _, dir := range exclusions {
		exclusionMap[dir] = true
	}

	return &SimpleTree{
		root:        root,
		exclusions:  exclusionMap,
		maxEntries:  maxEntries,
		autoExclude: true,
	}
}

// Print returns a string representation of the directory tree
func (tree *SimpleTree) Print() string {
	var b strings.Builder
	tree.printDir(tree.root, 0, &b, "")
	return b.String()
}

// countEntries recursively counts all entries in a directory
func (tree *SimpleTree) countEntries(path string) int {
	count := 0
	entries, err := os.ReadDir(path)
	if err != nil {
		return count
	}

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}

		count++
		if info.IsDir() {
			// Skip counting for excluded directories to avoid scanning large dirs
			if tree.exclusions[entry.Name()] {
				continue
			}
			count += tree.countEntries(filepath.Join(path, entry.Name()))
		}
	}

	return count
}

// SetMaxEntries sets the threshold for auto-exclusion
func (tree *SimpleTree) SetMaxEntries(maxEntries int) {
	tree.maxEntries = maxEntries
}

// SetAutoExclude enables or disables auto-exclusion
func (tree *SimpleTree) SetAutoExclude(autoExclude bool) {
	tree.autoExclude = autoExclude
}

// printDir recursively prints the directory structure
func (tree *SimpleTree) printDir(path string, depth int, b *strings.Builder, parentPrefix string) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}

	// Print the root directory at depth 0
	if depth == 0 {
		b.WriteString(fmt.Sprintf("%s\n", filepath.Base(path)))
	}

	for i, entry := range entries {
		fullPath := filepath.Join(path, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}

		isLast := i == len(entries)-1
		prefix := "└── "
		if !isLast {
			prefix = "├── "
		}

		indent := parentPrefix + prefix

		if info.IsDir() {
			b.WriteString(fmt.Sprintf("%s%s/", indent, entry.Name()))

			// Check if this directory should be excluded (but still shown)
			if tree.exclusions[entry.Name()] {
				b.WriteString("\n")
				continue // Skip contents of excluded directories
			}

			// Check for auto-exclusion based on entry count if enabled
			if tree.autoExclude {
				entryCount := tree.countEntries(fullPath)
				if entryCount > tree.maxEntries {
					b.WriteString(fmt.Sprintf(" [%d entries, contents hidden]\n", entryCount))
					continue
				}
			}

			b.WriteString("\n")

			// Build prefix for child entries
			childPrefix := parentPrefix
			if isLast {
				childPrefix += "    "
			} else {
				childPrefix += "│   "
			}

			tree.printDir(fullPath, depth+1, b, childPrefix)
		} else {
			b.WriteString(fmt.Sprintf("%s%s\n", indent, entry.Name()))
		}
	}
}

// AddExclusion adds a directory name to the exclusion list
func (tree *SimpleTree) AddExclusion(dirName string) {
	tree.exclusions[dirName] = true
}

// RemoveExclusion removes a directory name from the exclusion list
func (tree *SimpleTree) RemoveExclusion(dirName string) {
	delete(tree.exclusions, dirName)
}

// SimplePrint function provides a simple way to get a tree representation
func SimplePrint(dir string) string {
	tree := New(dir)
	return tree.Print()
}

// SimplePrintWithExclusions prints a tree with custom exclusions
func SimplePrintWithExclusions(dir string, exclusions []string) string {
	tree := NewWithExclusions(dir, exclusions)
	return tree.Print()
}

// SimplePrintWithThreshold prints a tree with a custom entry threshold
func SimplePrintWithThreshold(dir string, maxEntries int) string {
	tree := NewWithCustomThreshold(dir, maxEntries)
	return tree.Print()
}

// SimplePrintWithExclusionsAndThreshold prints a tree with custom exclusions and entry threshold
func SimplePrintWithExclusionsAndThreshold(dir string, exclusions []string, maxEntries int) string {
	tree := NewWithExclusionsAndThreshold(dir, exclusions, maxEntries)
	return tree.Print()
}
