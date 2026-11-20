package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masacento/honyaku/internal/epub"
	"github.com/masacento/honyaku/internal/profile"
)

// buildBook assembles a minimal epub-like book with an OPF, one content
// document, and a container.
func buildBook() *epub.Book {
	opf := `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata/><manifest/>
  <spine><itemref idref="c1"/></spine>
</package>`
	html := `<?xml version="1.0"?>
<html><head><title>t</title></head><body><p>hello</p></body></html>`
	container := `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles>
</container>`
	return &epub.Book{
		OPF: epub.OPF{Path: "OEBPS/content.opf"},
		Entries: []epub.Entry{
			{Name: "META-INF/container.xml", Data: []byte(container)},
			{Name: "OEBPS/content.opf", Data: []byte(opf)},
			{Name: "OEBPS/ch01.xhtml", Data: []byte(html)},
			{Name: "OEBPS/style.css", Data: []byte("p { margin: 0 }")},
		},
	}
}

func entryData(b *epub.Book, name string) string {
	d, _ := b.Data(name)
	return string(d)
}

func TestApplyOutputVertical(t *testing.T) {
	book := buildBook()
	err := ApplyOutput(book, profile.Output{
		WritingMode: "vertical-rl",
		Direction:   "rtl",
		Font:        `"Noto Serif JP", serif`,
	})
	if err != nil {
		t.Fatal(err)
	}
	ch := entryData(book, "OEBPS/ch01.xhtml")
	if !strings.Contains(ch, "writing-mode: vertical-rl") {
		t.Errorf("writing-mode が注入されていない: %s", ch)
	}
	if !strings.Contains(ch, `font-family: "Noto Serif JP", serif`) {
		t.Errorf("font-family が注入されていない: %s", ch)
	}
	opf := entryData(book, "OEBPS/content.opf")
	if !strings.Contains(opf, `page-progression-direction="rtl"`) {
		t.Errorf("spine に page-progression-direction がない: %s", opf)
	}
}

func TestApplyOutputNoop(t *testing.T) {
	book := buildBook()
	before := entryData(book, "OEBPS/ch01.xhtml")
	if err := ApplyOutput(book, profile.Output{}); err != nil {
		t.Fatal(err)
	}
	if got := entryData(book, "OEBPS/ch01.xhtml"); got != before {
		t.Errorf("空の Output で変更された")
	}
}

func TestApplyOutputIdempotentDirection(t *testing.T) {
	book := buildBook()
	o := profile.Output{Direction: "rtl"}
	if err := ApplyOutput(book, o); err != nil {
		t.Fatal(err)
	}
	if err := ApplyOutput(book, o); err != nil {
		t.Fatal(err)
	}
	opf := entryData(book, "OEBPS/content.opf")
	if n := strings.Count(opf, "page-progression-direction"); n != 1 {
		t.Errorf("page-progression-direction が %d 個ある", n)
	}
}

func TestPackWithOutput(t *testing.T) {
	// end-to-end: write a work tree, pack with a vertical profile, unzip and check.
	work := t.TempDir()
	if err := os.MkdirAll(filepath.Join(work, "src", "OEBPS", "META-INF"), 0o750); err != nil {
		t.Fatal(err)
	}
	book := buildBook()
	for _, e := range book.Entries {
		dst := filepath.Join(work, "src", filepath.FromSlash(e.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, e.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	meta := Meta{Entries: []EntryMeta{
		{Name: "META-INF/container.xml"},
		{Name: "OEBPS/content.opf"},
		{Name: "OEBPS/ch01.xhtml"},
		{Name: "OEBPS/style.css"},
	}}
	if err := writeJSON(filepath.Join(work, "epub.json"), meta); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out.epub")
	if err := Pack(work, out, WithOutput(&profile.Output{WritingMode: "vertical-rl", Direction: "rtl"})); err != nil {
		t.Fatal(err)
	}
	b, err := epub.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	ch, _ := b.Data("OEBPS/ch01.xhtml")
	if !strings.Contains(string(ch), "writing-mode: vertical-rl") {
		t.Errorf("packed epub に writing-mode がない")
	}
	if !strings.Contains(spineXML(b), `page-progression-direction="rtl"`) {
		t.Errorf("packed epub の spine が rtl でない")
	}
}

func spineXML(b *epub.Book) string {
	d, _ := b.Data(b.OPF.Path)
	return string(d)
}
