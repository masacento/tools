package gitutils

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// GitInfo contains information about the git repository
type GitInfo struct {
	Exists         bool
	HasUncommitted bool
	UserName       string
	RemoteURL      string
	CommitCount    int
	IsOwnProject   bool
	RecentCommits  []CommitInfo
}

// CommitInfo contains information about a single commit
type CommitInfo struct {
	Hash    string
	Author  string
	Date    string
	Message string
}

// AnalyzeGit analyzes the git repository at the given path
func AnalyzeGit(path string, userName string) (GitInfo, error) {
	info := GitInfo{}

	// Check if .git directory exists
	gitDir := filepath.Join(path, ".git")
	if _, err := os.Stat(gitDir); os.IsNotExist(err) {
		// Not a git repository
		return info, nil
	}
	info.Exists = true

	// Check for uncommitted files
	uncommitted, err := hasUncommittedFiles(path)
	if err != nil {
		// If checking uncommitted files fails, continue but log it
		info.HasUncommitted = false
	} else {
		info.HasUncommitted = uncommitted
	}

	// Get git username
	gitUserName, err := getConfigValue(path, "user.name")
	if err != nil {
		// If getting username fails, continue but log it
		info.UserName = ""
	} else {
		info.UserName = gitUserName
	}

	// Get remote URL
	remoteURL, err := getRemoteURL(path)
	if err != nil {
		// If getting remote URL fails, continue but log it
		info.RemoteURL = ""
	} else {
		info.RemoteURL = remoteURL
	}

	// Get commit count
	commitCount, err := getCommitCount(path)
	if err != nil {
		// If getting commit count fails, continue but log it
		info.CommitCount = 0
	} else {
		info.CommitCount = commitCount
	}

	// Get recent commits
	commits, err := getRecentCommits(path)
	if err != nil {
		// If getting recent commits fails, continue but log it
		info.RecentCommits = []CommitInfo{}
	} else {
		info.RecentCommits = commits
	}

	// Determine if this is the user's own project
	info.IsOwnProject = isOwnProject(info.RemoteURL, userName, gitUserName, commitCount, commits)

	return info, nil
}

// hasUncommittedFiles checks if there are uncommitted files in the repository
func hasUncommittedFiles(path string) (bool, error) {
	cmd := exec.Command("git", "-C", path, "status", "--porcelain")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return false, err
	}
	return out.Len() > 0, nil
}

// getConfigValue gets a git configuration value
func getConfigValue(path, key string) (string, error) {
	cmd := exec.Command("git", "-C", path, "config", "--global", key)
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		// Try local config if global fails
		cmd = exec.Command("git", "-C", path, "config", key)
		cmd.Stdout = &out
		err = cmd.Run()
		if err != nil {
			return "", err
		}
	}
	return strings.TrimSpace(out.String()), nil
}

// getRemoteURL gets the remote URL of the repository
func getRemoteURL(path string) (string, error) {
	cmd := exec.Command("git", "-C", path, "config", "--get", "remote.origin.url")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// getCommitCount gets the total number of commits in the repository
func getCommitCount(path string) (int, error) {
	cmd := exec.Command("git", "-C", path, "rev-list", "--count", "HEAD")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return 0, err
	}
	var count int
	_, err = fmt.Sscanf(out.String(), "%d", &count)
	return count, err
}

// getRecentCommits gets the most recent commits
func getRecentCommits(path string) ([]CommitInfo, error) {
	cmd := exec.Command("git", "-C", path, "log", "--oneline", "-n", "10", "--pretty=format:%h|%an|%ci|%s")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return nil, err
	}

	lines := strings.Split(out.String(), "\n")
	commits := make([]CommitInfo, 0, len(lines))

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) < 4 {
			continue
		}
		commits = append(commits, CommitInfo{
			Hash:    parts[0],
			Author:  parts[1],
			Date:    parts[2],
			Message: parts[3],
		})
	}

	return commits, nil
}

// isOwnProject determines if this is the user's own project
func isOwnProject(remoteURL, userName, gitUserName string, commitCount int, commits []CommitInfo) bool {
	// If both user names match, it's likely the user's own project
	if gitUserName != "" && userName != "" && strings.EqualFold(gitUserName, userName) {
		return true
	}

	// If the remote URL contains the username, it's likely the user's own project
	if userName != "" && strings.Contains(remoteURL, userName) {
		return true
	}

	// Check if git username has parts of the system username (for cases like "Masa Cento" vs "masacento")
	if gitUserName != "" && userName != "" {
		gitUserNameParts := strings.Fields(gitUserName)
		for _, part := range gitUserNameParts {
			if strings.Contains(strings.ToLower(userName), strings.ToLower(part)) ||
				strings.Contains(strings.ToLower(part), strings.ToLower(userName)) {
				return true
			}
		}
	}

	return false
}

// GetCurrentUser gets the current system user
func GetCurrentUser() (string, error) {
	if runtime.GOOS == "windows" {
		return os.Getenv("USERNAME"), nil
	}
	return os.Getenv("USER"), nil
}
