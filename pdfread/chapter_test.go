package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klippa-app/go-pdfium/requests"
)

// createTestPDF creates a multi-page PDF without bookmarks (no TOC) using go-pdfium itself.
func createTestPDF(t *testing.T, p *PDFProcessor, outputPath string, pageCount int) {
	t.Helper()

	doc, err := p.instance.FPDF_CreateNewDocument(&requests.FPDF_CreateNewDocument{})
	if err != nil {
		t.Fatalf("FPDF_CreateNewDocument failed: %v", err)
	}
	defer p.instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: doc.Document})

	for i := 0; i < pageCount; i++ {
		_, err := p.instance.FPDFPage_New(&requests.FPDFPage_New{
			Document:  doc.Document,
			PageIndex: i,
			Width:     612,
			Height:    792,
		})
		if err != nil {
			t.Fatalf("FPDFPage_New failed: %v", err)
		}

		textObj, err := p.instance.FPDFPageObj_NewTextObj(&requests.FPDFPageObj_NewTextObj{
			Document: doc.Document,
			Font:     "Helvetica",
			FontSize: 12,
		})
		if err != nil {
			t.Fatalf("FPDFPageObj_NewTextObj failed: %v", err)
		}

		_, err = p.instance.FPDFText_SetText(&requests.FPDFText_SetText{
			PageObject: textObj.PageObject,
			Text:       fmt.Sprintf("Test page %d", i+1),
		})
		if err != nil {
			t.Fatalf("FPDFText_SetText failed: %v", err)
		}

		page := requests.Page{
			ByIndex: &requests.PageByIndex{Document: doc.Document, Index: i},
		}

		_, err = p.instance.FPDFPage_InsertObject(&requests.FPDFPage_InsertObject{
			Page:       page,
			PageObject: textObj.PageObject,
		})
		if err != nil {
			t.Fatalf("FPDFPage_InsertObject failed: %v", err)
		}

		_, err = p.instance.FPDFPage_GenerateContent(&requests.FPDFPage_GenerateContent{
			Page: page,
		})
		if err != nil {
			t.Fatalf("FPDFPage_GenerateContent failed: %v", err)
		}
	}

	_, err = p.instance.FPDF_SaveWithVersion(&requests.FPDF_SaveWithVersion{
		Document:    doc.Document,
		Flags:       requests.SaveFlagNoIncremental,
		FileVersion: 14,
		FilePath:    &outputPath,
	})
	if err != nil {
		t.Fatalf("FPDF_SaveWithVersion failed: %v", err)
	}
}

// TestExtractAllPagesWhenNoTOC verifies that a PDF without bookmarks (TOC)
// falls back to extracting all pages into a single text file.
func TestExtractAllPagesWhenNoTOC(t *testing.T) {
	processor, err := NewPDFProcessor()
	if err != nil {
		t.Fatalf("NewPDFProcessor failed: %v", err)
	}
	defer processor.Close()

	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	pdfPath := filepath.Join(tmpDir, "no-toc.pdf")
	createTestPDF(t, processor, pdfPath, 3)

	extractor := NewChapterExtractor(processor)
	if err := extractor.ExtractChaptersByTOCWithLevel(pdfPath, 1); err != nil {
		t.Fatalf("ExtractChaptersByTOCWithLevel failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join("no-toc", "all.txt"))
	if err != nil {
		t.Fatalf("all.txt was not created: %v", err)
	}

	for i := 1; i <= 3; i++ {
		want := fmt.Sprintf("Test page %d", i)
		if !strings.Contains(string(data), want) {
			t.Errorf("all.txt does not contain %q", want)
		}
	}
}
