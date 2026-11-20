package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"epubtomd/internal/classify"
	"epubtomd/internal/convert"
	"epubtomd/internal/epub"
	"epubtomd/internal/writer"
)

type config struct {
	images    bool
	model     string

	mergeHead int
	minChars  int
	verbose   bool
	input     string
	output    string
}

func main() {
	cfg := parseFlags()
	if err := run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		if _, ok := err.(*argError); ok {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func parseFlags() config {
	var cfg config
	flag.BoolVar(&cfg.images, "images", false, "出力に画像を含める")
	flag.StringVar(&cfg.model, "model", "", "OpenAIモデル名 (既定: OPENAI_MODEL 環境変数または gpt-5)")

	flag.IntVar(&cfg.mergeHead, "merge-head", 600, "LLMに渡す各章冒頭の最大文字数")
	flag.IntVar(&cfg.minChars, "min-chars", 600, "章とみなす最小文字数")
	flag.BoolVar(&cfg.verbose, "verbose", false, "判定理由を出力")
	flag.Parse()

	if cfg.model == "" {
		cfg.model = os.Getenv("OPENAI_MODEL")
	}
	if cfg.model == "" {
		cfg.model = "gpt-5"
	}

	args := flag.Args()
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "Usage: epubtomd <input.epub> <outdir> [flags]")
		flag.PrintDefaults()
		os.Exit(2)
	}
	cfg.input = args[0]
	cfg.output = args[1]
	return cfg
}

type argError struct {
	msg string
}

func (e *argError) Error() string { return e.msg }

func run(cfg config) error {
	if _, err := os.Stat(cfg.input); err != nil {
		return &argError{msg: fmt.Sprintf("input file not found: %s", cfg.input)}
	}
	parent := filepath.Dir(cfg.output)
	if _, err := os.Stat(parent); err != nil {
		return &argError{msg: fmt.Sprintf("output parent directory not found: %s", parent)}
	}

	book, err := epub.Open(cfg.input)
	if err != nil {
		return fmt.Errorf("failed to open epub: %w", err)
	}
	defer book.Close()

	// Convert HTML to Markdown and optionally resolve images
	imageBytes := make(map[string][]byte)
	seenNames := make(map[string]bool)

	for i := range book.Chapters {
		rc := &book.Chapters[i]
		resolver := func(src string) (string, bool) {
			if !cfg.images {
				return "", false
			}
			data, err := book.ResolveImage(rc.Href, src)
			if err != nil {
				return "", false
			}
			name := uniqueName(filepath.Base(src), seenNames)
			imageBytes[name] = data
			return name, true
		}

		opt := convert.Options{
			KeepImages:   cfg.images,
			ResolveImage: resolver,
		}

		md, err := convert.ToMarkdown(rc.HTML, opt)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to convert chapter %d (%s): %v\n", rc.Index, rc.Title, err)
			md = ""
		}
		rc.Markdown = md
	}

	// Classification
	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		return &argError{msg: "OPENAI_API_KEY environment variable is required"}
	}

	classifyOpt := classify.Options{
		MergeHead: cfg.mergeHead,
		MinChars:  cfg.minChars,
		Model:     cfg.model,
		APIKey:    apiKey,
	}
	decisions, err := classify.Classify(context.Background(), book.Chapters, classifyOpt)
	if err != nil {
		return fmt.Errorf("classification failed: %w", err)
	}

	// Logging
	chapNo := 0
	for _, d := range decisions {
		rc := book.Chapters[d.Index]
		title := d.Title
		if title == "" {
			title = rc.Title
		}
		filename := "-"
		switch d.Kind {
		case classify.KindChapter:
			chapNo++
			filename = fmt.Sprintf("%02d_%s.md", chapNo, sanitizeForFile(title))
		case classify.KindFront:
			filename = "00_frontmatter.md"
		case classify.KindBack:
			filename = "backmatter.md"
		case classify.KindMergePrev:
			filename = "(merged)"
		case classify.KindSkip:
			filename = "(skipped)"
		}
		if cfg.verbose {
			fmt.Printf("[%d] %s %s -> %s (%s)\n", d.Index, d.Kind, title, filename, d.Why)
		} else {
			fmt.Printf("[%d] %s %s -> %s\n", d.Index, d.Kind, title, filename)
		}
	}

	wopt := writer.Options{
		KeepImages: cfg.images,
	}
	return writer.Write(cfg.output, book.Chapters, decisions, wopt, imageBytes)
}

func uniqueName(base string, seen map[string]bool) string {
	name := base
	if !seen[name] {
		seen[name] = true
		return name
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 2; ; i++ {
		name = fmt.Sprintf("%s_%d%s", stem, i, ext)
		if !seen[name] {
			seen[name] = true
			return name
		}
	}
}

func sanitizeForFile(text string) string {
	text = convert.SanitizeFilename(text)
	return convert.TruncateFilename(text, 50)
}
