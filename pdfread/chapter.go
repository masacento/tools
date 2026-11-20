package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/responses"
)

const MIN_CHAPTER_PAGES = 3

// Chapter represents a chapter in the PDF
type Chapter struct {
	Title     string
	StartPage int
	EndPage   int
}

// BookmarkItem represents a flattened bookmark with full hierarchical title
type BookmarkItem struct {
	bookmark  responses.GetBookmarksBookmark
	fullTitle string
}

// ChapterExtractor handles chapter extraction from PDFs
type ChapterExtractor struct {
	processor *PDFProcessor
}

// NewChapterExtractor creates a new chapter extractor
func NewChapterExtractor(processor *PDFProcessor) *ChapterExtractor {
	return &ChapterExtractor{
		processor: processor,
	}
}

// ExtractChaptersByTOC extracts chapters based on table of contents (level 1)
func (e *ChapterExtractor) ExtractChaptersByTOC(pdfPath string) error {
	return e.ExtractChaptersByTOCWithLevel(pdfPath, 1)
}

// ExtractChaptersByTOCWithLevel extracts chapters based on table of contents with specified hierarchy level
func (e *ChapterExtractor) ExtractChaptersByTOCWithLevel(pdfPath string, hierarchyLevel int) error {
	// Create output directory based on PDF basename
	basename := strings.TrimSuffix(filepath.Base(pdfPath), filepath.Ext(pdfPath))
	outputDir := basename
	err := os.MkdirAll(outputDir, 0755)
	if err != nil {
		return fmt.Errorf("failed to create directory %s: %v", outputDir, err)
	}

	// Open the PDF document
	document, cleanup, err := e.processor.OpenDocument(pdfPath)
	if err != nil {
		return err
	}
	defer cleanup()

	// Get the total page count
	totalPages, err := e.processor.GetPageCount(document)
	if err != nil {
		return err
	}

	// Get bookmarks (table of contents) with specified hierarchy level
	bookmarkItems, err := e.processor.GetBookmarksWithLevel(document, hierarchyLevel)
	if err != nil {
		return err
	}

	if len(bookmarkItems) == 0 {
		fmt.Printf("No bookmarks found at hierarchy level %d in this PDF. Extracting all pages instead.\n", hierarchyLevel)
		return e.extractAllPages(document, totalPages, outputDir)
	}

	// Extract chapters from bookmarks
	chapters := e.extractChaptersFromBookmarks(bookmarkItems, totalPages)

	// Filter chapters by minimum page count
	filteredChapters := e.filterChaptersByPageCount(chapters, MIN_CHAPTER_PAGES)

	fmt.Printf("Found %d chapters at level %d, %d meet minimum page requirement (%d pages)\n",
		len(chapters), hierarchyLevel, len(filteredChapters), MIN_CHAPTER_PAGES)

	// Extract text for each valid chapter with numbering
	for i, chapter := range filteredChapters {
		err := e.extractChapterTextWithNumber(document, chapter, outputDir, i+1)
		if err != nil {
			log.Printf("Error extracting chapter '%s': %v", chapter.Title, err)
		} else {
			fmt.Printf("Extracted chapter %d: %s (%d pages)\n", i+1, chapter.Title, chapter.EndPage-chapter.StartPage+1)
		}
	}

	return nil
}

// extractAllPages extracts text from all pages into a single text file (used when no TOC is available)
func (e *ChapterExtractor) extractAllPages(document references.FPDF_DOCUMENT, totalPages int, outputDir string) error {
	filePath := filepath.Join(outputDir, "all.txt")

	file, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	for pageIndex := 0; pageIndex < totalPages; pageIndex++ {
		pageText, err := e.processor.GetPageText(document, pageIndex)
		if err != nil {
			return err
		}

		_, err = file.WriteString(pageText)
		if err != nil {
			return err
		}

		if pageIndex < totalPages-1 {
			_, err = file.WriteString("\n\n")
			if err != nil {
				return err
			}
		}
	}

	fmt.Printf("Extracted all %d pages to %s\n", totalPages, filePath)
	return nil
}

// extractChaptersFromBookmarks converts bookmarks to chapters with proper page ranges
func (e *ChapterExtractor) extractChaptersFromBookmarks(bookmarkItems []BookmarkItem, totalPages int) []Chapter {
	var chapters []Chapter

	// Sort by page index to ensure proper ordering
	for i := 0; i < len(bookmarkItems); i++ {
		for j := i + 1; j < len(bookmarkItems); j++ {
			if bookmarkItems[i].bookmark.DestInfo != nil && bookmarkItems[j].bookmark.DestInfo != nil {
				if bookmarkItems[i].bookmark.DestInfo.PageIndex > bookmarkItems[j].bookmark.DestInfo.PageIndex {
					bookmarkItems[i], bookmarkItems[j] = bookmarkItems[j], bookmarkItems[i]
				}
			}
		}
	}

	// Create chapters with proper end pages
	for i, item := range bookmarkItems {
		if item.bookmark.DestInfo == nil {
			continue
		}

		chapter := Chapter{
			Title:     sanitizeFilename(item.fullTitle),
			StartPage: item.bookmark.DestInfo.PageIndex,
		}

		// Determine end page
		if i+1 < len(bookmarkItems) && bookmarkItems[i+1].bookmark.DestInfo != nil {
			chapter.EndPage = bookmarkItems[i+1].bookmark.DestInfo.PageIndex - 1
		} else {
			chapter.EndPage = totalPages - 1
		}

		// Ensure we have at least one page
		if chapter.EndPage < chapter.StartPage {
			chapter.EndPage = chapter.StartPage
		}

		chapters = append(chapters, chapter)
	}

	return chapters
}

// filterChaptersByPageCount filters chapters by minimum page count
func (e *ChapterExtractor) filterChaptersByPageCount(chapters []Chapter, minPages int) []Chapter {
	var filtered []Chapter

	for _, chapter := range chapters {
		pageCount := chapter.EndPage - chapter.StartPage + 1
		if pageCount >= minPages {
			filtered = append(filtered, chapter)
		}
	}

	return filtered
}

// extractChapterTextWithNumber extracts text for a specific chapter
func (e *ChapterExtractor) extractChapterTextWithNumber(document references.FPDF_DOCUMENT, chapter Chapter, outputDir string, chapterNumber int) error {
	// Create filename with numbering
	filename := fmt.Sprintf("%d. %s.txt", chapterNumber, chapter.Title)
	filePath := filepath.Join(outputDir, filename)

	file, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	// Extract text from each page in the chapter
	for pageIndex := chapter.StartPage; pageIndex <= chapter.EndPage; pageIndex++ {
		pageText, err := e.processor.GetPageText(document, pageIndex)
		if err != nil {
			return err
		}

		// Write the text to file
		_, err = file.WriteString(pageText)
		if err != nil {
			return err
		}

		// Add separator between pages (except for the last page)
		if pageIndex < chapter.EndPage {
			_, err = file.WriteString("\n\n")
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// flattenBookmarks recursively flattens bookmarks with hierarchical titles
func flattenBookmarks(bookmarks []responses.GetBookmarksBookmark, parentTitle string) []BookmarkItem {
	var items []BookmarkItem

	for _, bookmark := range bookmarks {
		// Create full title with hierarchy
		fullTitle := bookmark.Title
		if parentTitle != "" {
			fullTitle = parentTitle + " - " + bookmark.Title
		}

		// Add current bookmark if it has a destination
		if bookmark.DestInfo != nil {
			items = append(items, BookmarkItem{
				bookmark:  bookmark,
				fullTitle: fullTitle,
			})
		}

		// Recursively process children
		if len(bookmark.Children) > 0 {
			childItems := flattenBookmarks(bookmark.Children, fullTitle)
			items = append(items, childItems...)
		}
	}

	return items
}
