package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/masacento/repotidy/ostree"
)

func main() {
	// Use current directory or specify one as command line argument
	dir := "."
	if len(os.Args) > 1 {
		dir = os.Args[1]
	}

	// Get absolute path
	absPath, err := filepath.Abs(dir)
	if err != nil {
		fmt.Printf("Error getting absolute path: %v\n", err)
		return
	}

	// Print tree using our simple implementation
	fmt.Println("=== Simple Tree Implementation ===")
	tree := ostree.New(absPath)
	fmt.Println(tree.Print())

	// Print tree with custom exclusions
	fmt.Println("\n=== Tree with Custom Exclusions (.git, go.sum) ===")
	customTree := ostree.NewWithExclusions(absPath, []string{".git", "go.sum"})
	fmt.Println(customTree.Print())

	// Or use the SimplePrint convenience function
	fmt.Println("\n=== Using SimplePrint Function ===")
	fmt.Println(ostree.SimplePrint(absPath))
}
