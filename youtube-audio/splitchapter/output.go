package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteChapterTextFiles writes each chapter to a separate text file
// Files are named chapter_01.txt, chapter_02.txt, etc.
// Each file contains only the text content (no timestamps, no speaker info)
func WriteChapterTextFiles(chapters []Chapter, outputDir string) error {
	// Create output directory if it doesn't exist
	if outputDir != "" && outputDir != "." {
		if err := os.MkdirAll(outputDir, 0755); err != nil {
			return fmt.Errorf("failed to create output directory: %w", err)
		}
	}

	// Write each chapter to a separate file
	for _, chapter := range chapters {
		// Build file path
		filename := fmt.Sprintf("chapter_%02d.txt", chapter.ID)
		filepath := filepath.Join(outputDir, filename)

		// Collect all text entries
		var texts []string
		for _, entry := range chapter.Entries {
			text := strings.TrimSpace(entry.Text)
			if text != "" {
				texts = append(texts, text)
			}
		}

		// Join all texts with spaces
		content := strings.Join(texts, " ")

		// Write to file
		if err := os.WriteFile(filepath, []byte(content), 0644); err != nil {
			return fmt.Errorf("failed to write chapter file %s: %w", filepath, err)
		}
	}

	return nil
}



