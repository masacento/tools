package chunker

import (
	"strings"
	"testing"

	"github.com/masacento/honyaku/internal/docmodel"
)

func doc() *docmodel.Document {
	mk := func(id, kind, text string, tr bool) docmodel.Block {
		return docmodel.Block{ID: id, File: "ch01.html", Kind: kind, Text: text, Translatable: tr}
	}
	return &docmodel.Document{Files: []docmodel.FileDoc{{
		Path: "OEBPS/ch01.html",
		Blocks: []docmodel.Block{
			mk("ch01.html#b0000", "h1", "Chapter 1", true),
			mk("ch01.html#b0001", "p", strings.Repeat("あ", 1200), true),
			mk("ch01.html#b0002", "p", strings.Repeat("い", 1200), true),
			mk("ch01.html#b0003", "p", "", false), // empty
			mk("ch01.html#b0004", "h2", "Section", true),
			mk("ch01.html#b0005", "p", strings.Repeat("う", 900), true),
		},
	}}}
}

func TestBuild(t *testing.T) {
	chunks := Build(doc(), 2000, 3200)
	if len(chunks) != 2 {
		t.Fatalf("チャンク数 = %d (want 2)", len(chunks))
	}
	// headings start chunks
	if chunks[0].Blocks[0].Kind != "h1" {
		t.Errorf("最初のチャンクが h1 で始まっていない: %s", chunks[0].Blocks[0].Kind)
	}
	if chunks[1].Blocks[0].Kind != "h2" {
		t.Errorf("h2 がチャンク先頭に来ていない: %s", chunks[1].Blocks[0].Kind)
	}
	// heading hierarchy is propagated
	if len(chunks[1].Headings) != 2 || chunks[1].Headings[0] != "Chapter 1" {
		t.Errorf("見出し階層 = %v", chunks[1].Headings)
	}
	// non-translatable blocks are not included but become Context candidates
	for _, ch := range chunks {
		for _, b := range ch.Blocks {
			if b.Text == "" {
				t.Errorf("空ブロックが含まれている: %s", b.ID)
			}
		}
	}
}
