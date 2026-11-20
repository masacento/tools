package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
)

func main() {
	scanner := bufio.NewScanner(os.Stdin)
	var inCodeBlock bool
	var output []string

	// Match code fences ending with .md (e.g., ```md, ```markdown, ```epubread/path.md)
	mdLangPattern := regexp.MustCompile("^```.*\\.md\\s*$")
	codeBlockEndPattern := regexp.MustCompile("^```$")

	for scanner.Scan() {
		line := scanner.Text()

		if mdLangPattern.MatchString(line) {
			// Opening fence with .md language - skip it and enter code block mode
			inCodeBlock = true
			continue
		} else if inCodeBlock && codeBlockEndPattern.MatchString(line) {
			// Closing fence - skip it and exit code block mode
			inCodeBlock = false
			continue
		} else if inCodeBlock {
			// Inside md code block - skip all content
			continue
		} else {
			// Outside code block - output as-is
			output = append(output, line)
		}
	}

	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "Error reading input: %v\n", err)
		os.Exit(1)
	}

	for _, line := range output {
		fmt.Println(line)
	}
}
