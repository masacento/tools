// Package chunker greedily packs a sequence of blocks into translation chunks.
// It never crosses block boundaries, never splits right under a heading, and
// cuts at an approximate character count.
package chunker

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/masacento/honyaku/internal/docmodel"
)

// ChunkBlock is a translatable block included in a chunk.
type ChunkBlock struct {
	ID      string `json:"id"`
	Ordinal int    `json:"ordinal"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
}

// Chunk is a translation unit passed to the LLM at once.
type Chunk struct {
	ID       string       `json:"id"`       // e.g. "ch01.html#c0000"
	File     string       `json:"file"`     // path within the zip
	Headings []string     `json:"headings"` // heading hierarchy (outer → inner)
	Context  []string     `json:"context"`  // reference from preceding blocks (not translated)
	Blocks   []ChunkBlock `json:"blocks"`
	Chars    int          `json:"chars"`
}

const (
	DefaultTarget = 2000 // target character count
	DefaultMax    = 3200 // maximum character count
)

// builder accumulates the chunk currently being packed.
type builder struct {
	chunks   *[]Chunk
	file     string
	target   int
	maxChars int
	headings []string
	tail     []string // recent block texts, used as context for the next chunk
	cur      Chunk
}

// Build converts a Document into a sequence of chunks. Target and max are
// approximate character counts.
func Build(doc *docmodel.Document, target, maxChars int) []Chunk {
	if target <= 0 {
		target = DefaultTarget
	}
	if maxChars <= 0 {
		maxChars = DefaultMax
	}
	var chunks []Chunk
	for _, f := range doc.Files {
		b := builder{chunks: &chunks, file: f.Path, target: target, maxChars: maxChars, cur: Chunk{File: f.Path}}
		for _, blk := range f.Blocks {
			b.add(blk)
		}
		b.flush()
	}
	return chunks
}

// add appends one block, flushing the current chunk when needed.
func (b *builder) add(blk docmodel.Block) {
	if headingLevel(blk.Kind) > 0 && blk.Translatable {
		b.flush() // start a new chunk at headings (never split right under one)
		b.pushHeading(blk)
	}
	if !blk.Translatable {
		b.tail = appendTail(b.tail, plain(blk.Text))
		return
	}
	if b.cur.Chars > 0 && b.cur.Chars+runeLen(blk.Text) > b.maxChars {
		b.flush()
	}
	if len(b.cur.Blocks) == 0 {
		b.cur.Context = append([]string{}, b.tail...) // context from before the chunk
	}
	b.cur.Headings = append([]string{}, b.headings...)
	b.cur.Blocks = append(b.cur.Blocks, ChunkBlock{
		ID:      blk.ID,
		Ordinal: blk.Ordinal,
		Kind:    blk.Kind,
		Text:    blk.Text,
	})
	b.cur.Chars += runeLen(blk.Text)
	if b.cur.Chars >= b.target {
		b.flush()
	}
	b.tail = appendTail(b.tail, plain(blk.Text))
}

// pushHeading records a heading, truncating deeper levels.
func (b *builder) pushHeading(blk docmodel.Block) {
	lv := headingLevel(blk.Kind)
	for len(b.headings) >= lv {
		b.headings = b.headings[:len(b.headings)-1]
	}
	b.headings = append(b.headings, plain(blk.Text))
}

// flush emits the current chunk if it has any blocks.
func (b *builder) flush() {
	if len(b.cur.Blocks) == 0 {
		return
	}
	b.cur.ID = fmt.Sprintf("%s#c%04d", filepath.Base(b.file), len(*b.chunks))
	*b.chunks = append(*b.chunks, b.cur)
	b.cur = Chunk{File: b.file}
}

func appendTail(tail []string, text string) []string {
	if text == "" {
		return tail
	}
	tail = append(tail, text)
	if len(tail) > 2 {
		tail = tail[len(tail)-2:]
	}
	return tail
}

// tokenRx matches token pair markers (⟦n⟧ / ⟦/n⟧).
var tokenRx = regexp.MustCompile(`⟦/?\d+⟧`)

// plain returns human-readable text with token pairs stripped.
func plain(s string) string {
	return strings.Join(strings.Fields(tokenRx.ReplaceAllString(s, " ")), " ")
}

// runeLen returns the character count (number of runes).
func runeLen(s string) int { return utf8.RuneCountInString(s) }

func headingLevel(kind string) int {
	if len(kind) == 2 && kind[0] == 'h' && kind[1] >= '1' && kind[1] <= '6' {
		return int(kind[1] - '0')
	}
	return 0
}
