package epubread

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/PuerkitoBio/goquery"
	"github.com/timsims/pamphlet"
)

// EpubToMarkdown converts an EPUB file to markdown files
type EpubToMarkdown struct {
	Path             string
	Book             *pamphlet.Book
	MinChapterLength int
	OutputDir        string
}

// NewEpubToMarkdown creates a new converter instance
func NewEpubToMarkdown(path string, outputDir string, minChapterLength int) (*EpubToMarkdown, error) {
	parser, err := pamphlet.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open epub file: %w", err)
	}
	book := parser.GetBook()

	return &EpubToMarkdown{
		Path:             path,
		Book:             book,
		MinChapterLength: minChapterLength,
		OutputDir:        outputDir,
	}, nil
}

// ConvertToMarkdownFiles converts EPUB chapters to individual markdown files
func (e *EpubToMarkdown) ConvertToMarkdownFiles() error {
	// Create output directory if it doesn't exist
	if err := os.MkdirAll(e.OutputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	validChapterCount := 0
	for originalIndex, chapter := range e.Book.Chapters {
		fmt.Printf("Processing chapter %d: %s\n", originalIndex+1, chapter.Title)

		xhtmlContent, err := chapter.GetContent()
		if err != nil {
			fmt.Printf("Warning: Error getting content for chapter %d (%s): %v\n", originalIndex+1, chapter.Title, err)
			continue
		}

		markdownContent, err := toMarkdown(xhtmlContent)
		if err != nil {
			fmt.Printf("Warning: Error converting chapter %d (%s) to markdown: %v\n", originalIndex+1, chapter.Title, err)
			continue
		}

		// Sanitize markdown content to remove control characters
		markdownContent = sanitizeText(markdownContent)

		// Skip chapters that are too short
		if len(markdownContent) < e.MinChapterLength {
			fmt.Printf("Skipping chapter %d (%s): too short (%d chars)\n", originalIndex+1, chapter.Title, len(markdownContent))
			continue
		}

		// Create filename from chapter title
		filename := e.createFilename(originalIndex+1, chapter.Title)
		filepath := filepath.Join(e.OutputDir, filename)

		// Write markdown file
		if err := os.WriteFile(filepath, []byte(markdownContent), 0644); err != nil {
			return fmt.Errorf("failed to write markdown file %s: %w", filepath, err)
		}

		fmt.Printf("Created: %s (%d chars)\n", filename, len(markdownContent))
		validChapterCount++
	}

	fmt.Printf("\nConversion completed! %d chapters converted to markdown files in %s\n", validChapterCount, e.OutputDir)
	return nil
}

// sanitizeText removes control characters and ensures valid UTF-8
func sanitizeText(text string) string {
	// Convert invalid UTF-8 sequences to valid UTF-8
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "")
	}

	// Remove control characters but keep basic whitespace (space, tab, newline)
	var result strings.Builder
	for _, r := range text {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' && r != ' ' {
			// Skip control characters
			continue
		}
		result.WriteRune(r)
	}

	return result.String()
}

// sanitizeFilename creates a safe filename from text
func sanitizeFilename(text string) string {
	// First sanitize the text to remove control characters
	text = sanitizeText(text)

	// Remove or replace filesystem-unsafe characters
	text = strings.ReplaceAll(text, " ", "_")
	text = strings.ReplaceAll(text, "/", "-")
	text = strings.ReplaceAll(text, "\\", "-")
	text = strings.ReplaceAll(text, ":", "-")
	text = strings.ReplaceAll(text, "*", "-")
	text = strings.ReplaceAll(text, "?", "-")
	text = strings.ReplaceAll(text, "\"", "-")
	text = strings.ReplaceAll(text, "'", "-")
	text = strings.ReplaceAll(text, "<", "-")
	text = strings.ReplaceAll(text, ">", "-")
	text = strings.ReplaceAll(text, "|", "-")
	text = strings.ReplaceAll(text, "\t", "_")
	text = strings.ReplaceAll(text, "\n", "_")
	text = strings.ReplaceAll(text, "\r", "_")

	// Remove any remaining non-printable characters using regex
	reg := regexp.MustCompile(`[^\x20-\x7E\p{L}\p{N}\p{M}_-]`)
	text = reg.ReplaceAllString(text, "")

	// Remove multiple consecutive underscores or hyphens
	multiUnderscore := regexp.MustCompile(`_{2,}`)
	text = multiUnderscore.ReplaceAllString(text, "_")
	multiHyphen := regexp.MustCompile(`-{2,}`)
	text = multiHyphen.ReplaceAllString(text, "-")

	// Trim leading/trailing special characters
	text = strings.Trim(text, "_-")

	// Ensure we have some content
	if text == "" {
		text = "untitled"
	}

	return text
}

// createFilename creates a safe filename from chapter index and title
func (e *EpubToMarkdown) createFilename(index int, title string) string {
	// Sanitize the title for use as filename
	cleanTitle := sanitizeFilename(title)

	// Limit length to ensure reasonable filename lengths
	if len(cleanTitle) > 50 {
		// Try to cut at a word boundary if possible
		if idx := strings.LastIndex(cleanTitle[:50], "_"); idx > 20 {
			cleanTitle = cleanTitle[:idx]
		} else if idx := strings.LastIndex(cleanTitle[:50], "-"); idx > 20 {
			cleanTitle = cleanTitle[:idx]
		} else {
			cleanTitle = cleanTitle[:50]
		}
	}

	return fmt.Sprintf("%02d_%s.md", index, cleanTitle)
}

// toMarkdown converts XHTML to markdown (copied from reference/mcp.go)
func toMarkdown(xhtml string) (string, error) {
	converter := htmltomarkdown.NewConverter("", true, nil)

	// Remove images
	converter.AddRules(htmltomarkdown.Rule{
		Filter: []string{"img"},
		Replacement: func(content string, selec *goquery.Selection, opt *htmltomarkdown.Options) *string {
			empty := ""
			return &empty
		},
	})

	// Remove footnote links
	converter.AddRules(htmltomarkdown.Rule{
		Filter: []string{"a"},
		Replacement: func(content string, selec *goquery.Selection, opt *htmltomarkdown.Options) *string {
			t := selec.AttrOr("epub:type", "")
			href := selec.AttrOr("href", "")
			// Only remove internal chapter links and footnote references
			if t == "rearnote" || t == "noteref" || strings.HasSuffix(href, ".xhtml") || strings.Contains(href, "#") {
				// Return the link text content instead of deleting completely
				text := selec.Text()
				return &text
			}
			return nil
		},
	})

	markdown, err := converter.ConvertString(xhtml)
	if err != nil {
		return "", err
	}
	return markdown, nil
}
