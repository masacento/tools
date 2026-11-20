package main

import (
	"flag"
	"log"
)

func main() {
	// Define command line flags
	hierarchyLevel := flag.Int("level", 1, "TOC hierarchy level to extract (default: 1)")
	showTOCOnly := flag.Bool("toc", false, "Show table of contents only (don't extract)")
	flag.Parse()

	// Check if PDF file is provided
	if flag.NArg() < 1 {
		log.Fatal("Usage: go run main.go [-level N] [-toc] <pdf_file>\n  -level: TOC hierarchy level (default: 1)\n  -toc: Show table of contents only")
	}

	pdfPath := flag.Arg(0)

	// Initialize PDF processor
	processor, err := NewPDFProcessor()
	if err != nil {
		log.Fatal("Failed to initialize PDF processor:", err)
	}
	defer processor.Close()

	// Always show TOC first
	err = processor.PrintTableOfContentsWithLevel(pdfPath, *hierarchyLevel)
	if err != nil {
		log.Fatal("Failed to print table of contents:", err)
	}

	// If toc-only flag is set, exit after showing TOC
	if *showTOCOnly {
		return
	}

	// Initialize chapter extractor
	extractor := NewChapterExtractor(processor)

	// Extract chapters based on TOC with specified hierarchy level
	err = extractor.ExtractChaptersByTOCWithLevel(pdfPath, *hierarchyLevel)
	if err != nil {
		log.Fatal("Failed to extract chapters:", err)
	}
}
