// Package workspace handles the intermediate artifacts in the work/ directory.
//
//	work/src/      raw zip entry files (original paths preserved)
//	work/epub.json metadata for repacking (entry order, etc.)
//	work/doc.json  block extraction results
package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/masacento/honyaku/internal/docmodel"
	"github.com/masacento/honyaku/internal/epub"
	"github.com/masacento/honyaku/internal/profile"
)

// EntryMeta holds entry information for repacking (content is in work/src/).
type EntryMeta struct {
	Name    string    `json:"name"`
	Method  uint16    `json:"method"`
	ModTime time.Time `json:"mod_time"`
}

// Meta is the content of work/epub.json.
type Meta struct {
	Source  string      `json:"source"`
	Entries []EntryMeta `json:"entries"`
}

// UnpackOption customizes Unpack.
type UnpackOption func(*unpackOptions)

type unpackOptions struct {
	skipRx *regexp.Regexp
}

// WithSkipRx overrides the frontmatter skip pattern used during extraction.
func WithSkipRx(rx *regexp.Regexp) UnpackOption {
	return func(o *unpackOptions) { o.skipRx = rx }
}

// Unpack extracts the epub into the work directory.
func Unpack(book *epub.Book, source, work string, opts ...UnpackOption) error {
	o := unpackOptions{}
	for _, f := range opts {
		f(&o)
	}
	for _, e := range book.Entries {
		if strings.HasSuffix(e.Name, "/") {
			continue // don't create real files for directory entries
		}
		dst := filepath.Join(work, "src", filepath.FromSlash(e.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		if err := os.WriteFile(dst, e.Data, 0o600); err != nil {
			return err
		}
	}
	meta := Meta{Source: source}
	for _, e := range book.Entries {
		meta.Entries = append(meta.Entries, EntryMeta{Name: e.Name, Method: e.Method, ModTime: e.ModTime})
	}
	if err := writeJSON(filepath.Join(work, "epub.json"), meta); err != nil {
		return err
	}
	doc, err := docmodel.Extract(book, filepath.Base(source), o.skipRx)
	if err != nil {
		return err
	}
	return writeJSON(filepath.Join(work, "doc.json"), doc)
}

// LoadDoc reads work/doc.json.
func LoadDoc(work string) (*docmodel.Document, error) {
	var doc docmodel.Document
	if err := readJSON(filepath.Join(work, "doc.json"), &doc); err != nil {
		return nil, err
	}
	return &doc, nil
}

// SaveDoc writes work/doc.json.
func SaveDoc(work string, doc *docmodel.Document) error {
	return writeJSON(filepath.Join(work, "doc.json"), doc)
}

// PackOption customizes Pack.
type PackOption func(*packOptions)

type packOptions struct {
	output *profile.Output
}

// WithOutput applies profile output settings (writing mode, direction, font)
// to the entries before writing the epub.
func WithOutput(o *profile.Output) PackOption {
	return func(p *packOptions) { p.output = o }
}

// Pack writes the contents of work/ to out as an epub.
// If ja/<zip path> exists, it takes precedence (overwrites translated files).
func Pack(work, out string, opts ...PackOption) error {
	po := packOptions{}
	for _, f := range opts {
		f(&po)
	}
	var meta Meta
	if err := readJSON(filepath.Join(work, "epub.json"), &meta); err != nil {
		return err
	}
	book := &epub.Book{}
	for _, em := range meta.Entries {
		if strings.HasSuffix(em.Name, "/") {
			book.Entries = append(book.Entries, epub.Entry{Name: em.Name})
			continue
		}
		data, err := readFile(work, em.Name)
		if err != nil {
			return err
		}
		book.Entries = append(book.Entries, epub.Entry{
			Name: em.Name, Method: em.Method, ModTime: em.ModTime, Data: data,
		})
	}
	if po.output != nil {
		if err := ApplyOutput(book, *po.output); err != nil {
			return err
		}
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	return book.Save(f)
}

// readFile prefers ja/ over src/ (translated files win).
func readFile(work, name string) ([]byte, error) {
	for _, dir := range []string{"ja", "src"} {
		p := filepath.Join(work, dir, filepath.FromSlash(name))
		if b, err := os.ReadFile(p); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("work/%s に %s がない", "src", name)
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("%s を読めない: %w", path, err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s を解釈できない: %w", path, err)
	}
	return nil
}
