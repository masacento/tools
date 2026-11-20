# ostree - Simple File Tree Library

ostree is a simple Go package for generating file system tree representations. It provides a clean way to visualize directory structures with proper nesting and formatting, with support for excluding specific directories like `.git`, `node_modules`, and `target`. It also includes auto-exclusion based on directory entry count to prevent overwhelming output from large directories.

## Features

- Clean tree visualization with proper indentation and branching
- Directory exclusion (shows excluded folders but hides their contents)
- Auto-exclusion based on entry count threshold
- Customizable exclusion lists and thresholds
- Simple API with convenience functions

## Installation

```go
import "github.com/masacento/explain/ostree"
```

## Usage

### Basic Usage

```go
package main

import (
    "fmt"
    "github.com/masacento/explain/ostree"
)

func main() {
    // Create a new tree from a directory with default exclusions
    tree := ostree.New("/path/to/directory")
    
    // Get the tree as a string
    fmt.Println(tree.Print())
    
    // Or use the convenience function
    fmt.Println(ostree.SimplePrint("/path/to/directory"))
}
```

### Custom Exclusions

```go
// Create a tree with custom exclusions
customTree := ostree.NewWithExclusions("/path/to/directory", []string{"logs", "cache"})
fmt.Println(customTree.Print())

// Or use the convenience function with custom exclusions
fmt.Println(ostree.SimplePrintWithExclusions("/path/to/directory", []string{"docs", "temp"}))
```

### Auto-Exclusion by Entry Count

```go
// Create a tree with custom entry threshold for auto-exclusion
thresholdTree := ostree.NewWithCustomThreshold("/path/to/directory", 100)
fmt.Println(thresholdTree.Print())

// Combine custom exclusions with custom threshold
combinedTree := ostree.NewWithExclusionsAndThreshold("/path/to/directory", 
    []string{"logs", "cache"}, 50)
fmt.Println(combinedTree.Print())
```

### Dynamic Configuration

```go
tree := ostree.New("/path/to/directory")

// Add or remove exclusions
tree.AddExclusion("build")
tree.RemoveExclusion("docs")

// Adjust auto-exclusion threshold
tree.SetMaxEntries(100)

// Enable/disable auto-exclusion
tree.SetAutoExclude(false)
```

## Example Output

```
project/
├── .git/
├── .gitignore
├── cmd/
│   └── server/
│       └── main.go
├── go.mod
├── go.sum
├── internal/
│   ├── db/
│   │   ├── connection.go
│   │   └── models.go
│   └── utils/
│       └── helpers.go
├── node_modules/ [2500 entries, contents hidden]
├── README.md
└── target/
```

## API Reference

### Constructors

#### `New(root string) *SimpleTree`
Creates a new SimpleTree instance with default exclusions (`.git`, `node_modules`, `target`) and a default threshold of 255 entries.

#### `NewWithExclusions(root string, exclusions []string) *SimpleTree`
Creates a new SimpleTree with custom directory exclusions and the default threshold of 255 entries.

#### `NewWithCustomThreshold(root string, maxEntries int) *SimpleTree`
Creates a new SimpleTree with a custom entry count threshold and default exclusions.

#### `NewWithExclusionsAndThreshold(root string, exclusions []string, maxEntries int) *SimpleTree`
Creates a new SimpleTree with both custom exclusions and a custom entry threshold.

### Methods

#### `(*SimpleTree) Print() string`
Returns a string representation of the directory tree.

#### `(*SimpleTree) AddExclusion(dirName string)`
Adds a directory name to the exclusion list.

#### `(*SimpleTree) RemoveExclusion(dirName string)`
Removes a directory name from the exclusion list.

#### `(*SimpleTree) SetMaxEntries(maxEntries int)`
Sets the threshold for auto-exclusion based on entry count.

#### `(*SimpleTree) SetAutoExclude(autoExclude bool)`
Enables or disables auto-exclusion based on entry count.

### Convenience Functions

#### `SimplePrint(dir string) string`
Convenience function that creates a tree with default exclusions and returns its string representation.

#### `SimplePrintWithExclusions(dir string, exclusions []string) string`
Convenience function that creates a tree with custom exclusions and returns its string representation.

#### `SimplePrintWithThreshold(dir string, maxEntries int) string`
Convenience function that creates a tree with a custom entry threshold and returns its string representation.

#### `SimplePrintWithExclusionsAndThreshold(dir string, exclusions []string, maxEntries int) string`
Convenience function that creates a tree with both custom exclusions and a custom entry threshold, then returns its string representation.

## Exclusions

### Default Exclusions

By default, ostree excludes the following directories from displaying their contents:
- `.git`
- `node_modules`
- `target`

These directories are still shown in the tree structure, but their contents are hidden for readability.

### Auto-Exclusion by Entry Count

ostree can automatically exclude directory contents when they exceed a specified number of entries to prevent overwhelming output.

- **Default threshold**: 255 entries
- **Behavior**: Directories with more entries than the threshold are shown with a notation like `[2500 entries, contents hidden]`
- **Configuration**: Customize the threshold using `NewWithCustomThreshold()`, `NewWithExclusionsAndThreshold()`, or `SetMaxEntries()`
- **Control**: Enable or disable auto-exclusion using `SetAutoExclude()`

This feature is particularly useful for projects with large directories that would otherwise make the tree output difficult to read.

## License

This package is part of the explain project.