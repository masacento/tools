package writer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"epubtomd/internal/classify"
)

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	chapters := []classify.RawChapter{
		{Index: 0, Title: "Intro", Markdown: "intro text"},
		{Index: 1, Title: "Chapter 1", Markdown: "chapter one"},
		{Index: 2, Title: "Outro", Markdown: "outro text"},
	}
	decisions := []classify.Decision{
		{Index: 0, Kind: classify.KindFront, Title: "Intro"},
		{Index: 1, Kind: classify.KindChapter, Title: "Chapter 1"},
		{Index: 2, Kind: classify.KindBack, Title: "Outro"},
	}
	opt := Options{KeepImages: false}
	if err := Write(dir, chapters, decisions, opt, nil); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	frontPath := filepath.Join(dir, "00_frontmatter.md")
	frontData, err := os.ReadFile(frontPath)
	if err != nil {
		t.Fatalf("missing 00_frontmatter.md: %v", err)
	}
	if !strings.Contains(string(frontData), "## Intro") {
		t.Errorf("00_frontmatter.md missing expected sections: %s", frontData)
	}

	backPath := filepath.Join(dir, "02_backmatter.md")
	backData, err := os.ReadFile(backPath)
	if err != nil {
		t.Fatalf("missing 02_backmatter.md: %v", err)
	}
	if !strings.Contains(string(backData), "## Outro") {
		t.Errorf("02_backmatter.md missing expected sections: %s", backData)
	}

	chapPath := filepath.Join(dir, "01_Chapter_1.md")
	if _, err := os.Stat(chapPath); err != nil {
		t.Errorf("missing chapter file: %v", err)
	}
}
