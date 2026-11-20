package main

import (
	"fmt"
	"io/ioutil"
	"os"
	"strings"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"github.com/klippa-app/go-pdfium/webassembly"
)

// PDFProcessor handles PDF operations
type PDFProcessor struct {
	pool     pdfium.Pool
	instance pdfium.Pdfium
}

// NewPDFProcessor creates a new PDF processor instance
func NewPDFProcessor() (*PDFProcessor, error) {
	// Init the PDFium library and return the instance to open documents.
	// You can tweak these configs to your need. Be aware that workers can use quite some memory.
	pool, err := webassembly.Init(webassembly.Config{
		MinIdle:  1, // Makes sure that at least x workers are always available
		MaxIdle:  1, // Makes sure that at most x workers are ever available
		MaxTotal: 1, // Maxium amount of workers in total, allows the amount of workers to grow when needed, items between total max and idle max are automatically cleaned up, while idle workers are kept alive so they can be used directly.
	})
	if err != nil {
		return nil, err
	}

	instance, err := pool.GetInstance(time.Second * 30)
	if err != nil {
		return nil, err
	}

	return &PDFProcessor{
		pool:     pool,
		instance: instance,
	}, nil
}

// Close releases the PDF processor resources
func (p *PDFProcessor) Close() {
	if p.pool != nil {
		p.pool.Close()
	}
}

// ExtractText extracts text from entire PDF and saves to output file
func (p *PDFProcessor) ExtractText(filePath string, output string) error {
	// Load the PDF file into a byte array.
	pdfBytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		return err
	}

	// Open the PDF using PDFium (and claim a worker)
	doc, err := p.instance.OpenDocument(&requests.OpenDocument{
		File: &pdfBytes,
	})
	if err != nil {
		return err
	}

	// Always close the document, this will release its resources.
	defer p.instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{
		Document: doc.Document,
	})

	// Get the page count
	pageCount, err := p.instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{
		Document: doc.Document,
	})
	if err != nil {
		return err
	}

	// Create output file
	f, err := os.Create(output)
	if err != nil {
		return err
	}
	defer f.Close()

	// Extract text from all pages
	for i := 0; i < pageCount.PageCount; i++ {
		pageText, err := p.instance.GetPageText(&requests.GetPageText{
			Page: requests.Page{
				ByIndex: &requests.PageByIndex{
					Document: doc.Document,
					Index:    i,
				},
			},
		})
		if err != nil {
			return err
		}

		// Write page header if there are multiple pages
		if pageCount.PageCount > 1 {
			_, err = f.WriteString(fmt.Sprintf("--- Page %d ---\n", i+1))
			if err != nil {
				return err
			}
		}

		// Write the text
		_, err = f.WriteString(pageText.Text)
		if err != nil {
			return err
		}

		// Add newline between pages
		if i < pageCount.PageCount-1 {
			_, err = f.WriteString("\n\n")
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// GetPageText extracts text from a specific page
func (p *PDFProcessor) GetPageText(document references.FPDF_DOCUMENT, pageIndex int) (string, error) {
	pageText, err := p.instance.GetPageText(&requests.GetPageText{
		Page: requests.Page{
			ByIndex: &requests.PageByIndex{
				Document: document,
				Index:    pageIndex,
			},
		},
	})
	if err != nil {
		return "", err
	}
	return pageText.Text, nil
}

// OpenDocument opens a PDF document and returns the document reference
func (p *PDFProcessor) OpenDocument(filePath string) (references.FPDF_DOCUMENT, func(), error) {
	// Load the PDF file into a byte array.
	pdfBytes, err := ioutil.ReadFile(filePath)
	if err != nil {
		return "", nil, err
	}

	// Open the PDF using PDFium (and claim a worker)
	doc, err := p.instance.OpenDocument(&requests.OpenDocument{
		File: &pdfBytes,
	})
	if err != nil {
		return "", nil, err
	}

	// Return document and cleanup function
	cleanup := func() {
		p.instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{
			Document: doc.Document,
		})
	}

	return doc.Document, cleanup, nil
}

// GetPageCount returns the total number of pages in the document
func (p *PDFProcessor) GetPageCount(document references.FPDF_DOCUMENT) (int, error) {
	pageCount, err := p.instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{
		Document: document,
	})
	if err != nil {
		return 0, err
	}
	return pageCount.PageCount, nil
}

// GetBookmarks returns the bookmarks (table of contents) from the document
func (p *PDFProcessor) GetBookmarks(document references.FPDF_DOCUMENT) ([]BookmarkItem, error) {
	return p.GetBookmarksWithLevel(document, 1)
}

// GetBookmarksWithLevel returns bookmarks up to specified hierarchy level
func (p *PDFProcessor) GetBookmarksWithLevel(document references.FPDF_DOCUMENT, maxLevel int) ([]BookmarkItem, error) {
	bookmarks, err := p.instance.GetBookmarks(&requests.GetBookmarks{
		Document: document,
	})
	if err != nil {
		return nil, err
	}

	if len(bookmarks.Bookmarks) == 0 {
		return nil, nil
	}

	// Extract chapters from bookmarks with level limit
	return flattenBookmarksWithLevel(bookmarks.Bookmarks, "", 1, maxLevel), nil
}

// PrintTableOfContents prints the table of contents to console (level 1)
func (p *PDFProcessor) PrintTableOfContents(filePath string) error {
	return p.PrintTableOfContentsWithLevel(filePath, 1)
}

// PrintTableOfContentsWithLevel prints the table of contents with specified hierarchy level
func (p *PDFProcessor) PrintTableOfContentsWithLevel(filePath string, maxLevel int) error {
	document, cleanup, err := p.OpenDocument(filePath)
	if err != nil {
		return err
	}
	defer cleanup()

	bookmarks, err := p.instance.GetBookmarks(&requests.GetBookmarks{
		Document: document,
	})
	if err != nil {
		return err
	}

	fmt.Printf("=== Table of Contents (Level %d) ===\n", maxLevel)
	if len(bookmarks.Bookmarks) == 0 {
		fmt.Println("No bookmarks found in this PDF.")
	} else {
		p.printBookmarksHierarchy(bookmarks.Bookmarks, 1, maxLevel, "")
	}
	fmt.Println("=========================================")

	return nil
}

// printBookmarksHierarchy recursively prints bookmarks with proper indentation
func (p *PDFProcessor) printBookmarksHierarchy(bookmarks []responses.GetBookmarksBookmark, currentLevel int, maxLevel int, indent string) {
	for _, bookmark := range bookmarks {
		if currentLevel <= maxLevel {
			fmt.Printf("%s- %s", indent, bookmark.Title)
			if bookmark.DestInfo != nil {
				fmt.Printf(" (Page %d)", bookmark.DestInfo.PageIndex+1)
			}
			fmt.Println()

			// Print children with increased indentation if within level limit
			if len(bookmark.Children) > 0 && currentLevel < maxLevel {
				p.printBookmarksHierarchy(bookmark.Children, currentLevel+1, maxLevel, indent+"  ")
			}
		}
	}
}

// sanitizeFilename replaces invalid characters for filenames
func sanitizeFilename(filename string) string {
	// Replace invalid characters for filenames
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"*", "_",
		"?", "_",
		"\"", "_",
		"<", "_",
		">", "_",
		"|", "_",
	)
	return replacer.Replace(filename)
}

// flattenBookmarksWithLevel recursively flattens bookmarks with hierarchical titles up to maxLevel
func flattenBookmarksWithLevel(bookmarks []responses.GetBookmarksBookmark, parentTitle string, currentLevel int, maxLevel int) []BookmarkItem {
	var items []BookmarkItem

	for _, bookmark := range bookmarks {
		// Create full title with hierarchy
		fullTitle := bookmark.Title
		if parentTitle != "" {
			fullTitle = parentTitle + " - " + bookmark.Title
		}

		// Add current bookmark if it has a destination and we're within level limit
		if bookmark.DestInfo != nil && currentLevel <= maxLevel {
			items = append(items, BookmarkItem{
				bookmark:  bookmark,
				fullTitle: fullTitle,
			})
		}

		// Recursively process children only if we haven't reached max level
		if len(bookmark.Children) > 0 && currentLevel < maxLevel {
			childItems := flattenBookmarksWithLevel(bookmark.Children, fullTitle, currentLevel+1, maxLevel)
			items = append(items, childItems...)
		}
	}

	return items
}
