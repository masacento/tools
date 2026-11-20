package main

//go:generate baml-cli generate

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/masacento/repotidy/baml_client"
	"github.com/masacento/repotidy/baml_client/types"
	"github.com/masacento/repotidy/gitutils"
	"github.com/masacento/repotidy/ostree"
)

func main() {
	// Parse command line flags
	var analyzeOnly bool
	flag.BoolVar(&analyzeOnly, "analyze-only", false, "Only perform git and tree analysis without AI explanation")
	flag.Parse()

	// Check if path is provided
	args := flag.Args()
	if len(args) == 0 {
		fmt.Println("Usage: repotidy [--analyze-only] <path>")
		os.Exit(1)
	}
	path := args[0]

	// Get absolute path
	absPath, err := filepath.Abs(path)
	if err != nil {
		fmt.Printf("Error getting absolute path: %v\n", err)
		os.Exit(1)
	}

	// Get current username for comparison
	currentUser, err := gitutils.GetCurrentUser()
	if err != nil {
		currentUser = "" // Continue even if we can't get username
	}

	// Analyze git repository (continue even if there are errors)
	gitInfo, err := gitutils.AnalyzeGit(absPath, currentUser)
	if err != nil {
		fmt.Printf("Warning: Error analyzing git repository: %v\n", err)
		// Create a default git info structure to continue
		gitInfo = gitutils.GitInfo{
			Exists:         false,
			HasUncommitted: false,
			UserName:       "",
			RemoteURL:      "",
			CommitCount:    0,
			IsOwnProject:   false,
			RecentCommits:  []gitutils.CommitInfo{},
		}
	}

	// Print git information
	fmt.Println("=== Git Repository Analysis ===")
	if gitInfo.Exists {
		fmt.Printf("Repository: %s\n", path)
		fmt.Printf("Remote URL: %s\n", gitInfo.RemoteURL)
		fmt.Printf("Git User Name: %s\n", gitInfo.UserName)
		fmt.Printf("Commits: %d\n", gitInfo.CommitCount)
		fmt.Printf("Uncommitted Changes: %v\n", gitInfo.HasUncommitted)
		fmt.Printf("Own Project: %v\n", gitInfo.IsOwnProject)

		if len(gitInfo.RecentCommits) > 0 {
			fmt.Println("\nRecent Commits:")
			for _, commit := range gitInfo.RecentCommits {
				fmt.Printf("  %s - %s (%s): %s\n", commit.Hash[:7], commit.Author, commit.Date[:10], commit.Message)
			}
		}

		// Show warning if there are uncommitted changes
		if gitInfo.HasUncommitted {
			fmt.Println("\n⚠️  WARNING: Repository has uncommitted changes!")
		}
	} else {
		fmt.Println("Not a Git repository")
	}

	// Print tree using our simple implementation
	fmt.Println("\n=== Directory Tree ===")
	tr := ostree.New(absPath)
	fmt.Println(tr.Print())

	// Read README.md content if it exists
	readmeContent := ""
	readmePath := filepath.Join(absPath, "README.md")
	if _, err := os.Stat(readmePath); err == nil {
		file, err := os.Open(readmePath)
		if err == nil {
			defer file.Close()
			scanner := bufio.NewScanner(file)
			var lines []string
			for scanner.Scan() {
				lines = append(lines, scanner.Text())
			}
			readmeContent = strings.Join(lines, "\n")
		}
	}

	// Convert gitutils.GitInfo to types.GitInfo for BAML
	bamlCommits := make([]types.GitCommit, len(gitInfo.RecentCommits))
	for i, commit := range gitInfo.RecentCommits {
		bamlCommits[i] = types.GitCommit{
			Hash:    commit.Hash,
			Author:  commit.Author,
			Date:    commit.Date,
			Message: commit.Message,
		}
	}

	bamlGitInfo := types.GitInfo{
		Exists:         gitInfo.Exists,
		HasUncommitted: gitInfo.HasUncommitted,
		UserName:       gitInfo.UserName,
		RemoteURL:      gitInfo.RemoteURL,
		CommitCount:    int64(gitInfo.CommitCount),
		IsOwnProject:   gitInfo.IsOwnProject,
		RecentCommits:  bamlCommits,
	}

	// Only perform AI explanation if not in analyze-only mode
	if !analyzeOnly {
		ctx := context.Background()
		exp, err := baml_client.Explain(ctx, path, tr.Print(), readmeContent, bamlGitInfo)
		if err != nil {
			fmt.Printf("Error explaining path: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("\n=== Repository Explanation ===")
		fmt.Println(exp.Description)
	}
}
