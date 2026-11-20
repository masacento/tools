package main

import (
	"fmt"
	"path/filepath"

	"github.com/masacento/repotidy/ostree"
)

func main() {
	// Get absolute path to test directory
	testDir := "testdir-many"
	absPath, err := filepath.Abs(testDir)
	if err != nil {
		fmt.Printf("Error getting absolute path: %v\n", err)
		return
	}

	// Example 1: Default behavior (max 255 entries)
	fmt.Println("=== Example 1: Default Behavior (max 255 entries) ===")
	tree1 := ostree.New(absPath)
	fmt.Println(tree1.Print())

	// Example 2: Custom threshold (5 entries)
	fmt.Println("\n=== Example 2: Custom Threshold (5 entries) ===")
	tree2 := ostree.NewWithCustomThreshold(absPath, 5)
	fmt.Println(tree2.Print())

	// Example 3: Very low threshold (1 entry)
	fmt.Println("\n=== Example 3: Very Low Threshold (1 entry) ===")
	tree3 := ostree.NewWithCustomThreshold(absPath, 1)
	fmt.Println(tree3.Print())

	// Example 4: Disable auto-exclusion
	fmt.Println("\n=== Example 4: Disable Auto-Exclusion ===")
	tree4 := ostree.New(absPath)
	tree4.SetAutoExclude(false)
	fmt.Println(tree4.Print())

	// Example 5: Dynamic threshold adjustment
	fmt.Println("\n=== Example 5: Dynamic Threshold Adjustment ===")
	tree5 := ostree.New(absPath)
	fmt.Println("Initial threshold (255):")
	tree5.SetMaxEntries(10)
	fmt.Println("After setting threshold to 10:")
	fmt.Println(tree5.Print())

	// Example 6: Using convenience functions
	fmt.Println("\n=== Example 6: Using Convenience Functions ===")
	fmt.Println("With threshold 3:")
	fmt.Println(ostree.SimplePrintWithThreshold(absPath, 3))

	// Example 7: Combining exclusions with threshold
	fmt.Println("\n=== Example 7: Exclusions + Threshold ===")
	exclusions := []string{"small"}
	fmt.Println("Excluding 'small' with threshold 100:")
	fmt.Println(ostree.SimplePrintWithExclusionsAndThreshold(absPath, exclusions, 100))
}
