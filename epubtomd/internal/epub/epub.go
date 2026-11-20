package epub

import (
	"archive/zip"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/timsims/pamphlet"
	"epubtomd/internal/classify"
)

type Book struct {
	Chapters    []classify.RawChapter
	zipR        *zip.ReadCloser
	manifestDir string
	manifest    map[string]manifestItem // href -> item
}

type manifestItem struct {
	ID        string
	Href      string
	MediaType string
	ZipPath   string
}

func Open(path string) (*Book, error) {
	parser, err := pamphlet.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open epub: %w", err)
	}
	book := parser.GetBook()

	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip: %w", err)
	}

	manifestDir, manifestMap, err := parseManifest(zr)
	if err != nil {
		zr.Close()
		return nil, err
	}

	chapters := make([]classify.RawChapter, 0, len(book.Chapters))
	for i, ch := range book.Chapters {
		html, err := ch.GetContent()
		if err != nil {
			continue
		}
		chapters = append(chapters, classify.RawChapter{
			Index: i,
			Title: ch.Title,
			Href:  ch.Href,
			Order: ch.Order,
			HTML:  html,
		})
	}

	// Sort by toc playOrder; items not in toc (Order==0) keep original relative order at the end
	sort.SliceStable(chapters, func(i, j int) bool {
		if chapters[i].Order == 0 && chapters[j].Order == 0 {
			return chapters[i].Index < chapters[j].Index
		}
		if chapters[i].Order == 0 {
			return false
		}
		if chapters[j].Order == 0 {
			return true
		}
		return chapters[i].Order < chapters[j].Order
	})
	for i := range chapters {
		chapters[i].Index = i
	}

	return &Book{
		Chapters:    chapters,
		zipR:        zr,
		manifestDir: manifestDir,
		manifest:    manifestMap,
	}, nil
}

func (b *Book) Close() error {
	if b.zipR != nil {
		return b.zipR.Close()
	}
	return nil
}

func (b *Book) ResolveImage(chapterHref, src string) ([]byte, error) {
	chZipPath := b.manifestDir + "/" + chapterHref
	baseDir := ""
	if idx := strings.LastIndex(chZipPath, "/"); idx >= 0 {
		baseDir = chZipPath[:idx]
	}

	// Resolve relative path
	resolved := src
	if baseDir != "" {
		resolved = baseDir + "/" + src
	}
	resolved = strings.ReplaceAll(resolved, "\\", "/")
	resolved = cleanPath(resolved)

	// Try direct lookup in zip
	for _, f := range b.zipR.File {
		if strings.EqualFold(f.Name, resolved) {
			return readZipFileAll(f)
		}
	}

	// Fallback: scan manifest by basename
	base := strings.ToLower(src)
	if idx := strings.LastIndex(base, "/"); idx >= 0 {
		base = base[idx+1:]
	}
	for _, item := range b.manifest {
		itemBase := item.Href
		if idx := strings.LastIndex(itemBase, "/"); idx >= 0 {
			itemBase = itemBase[idx+1:]
		}
		if strings.EqualFold(itemBase, base) {
			for _, f := range b.zipR.File {
				if strings.EqualFold(f.Name, item.ZipPath) {
					return readZipFileAll(f)
				}
			}
		}
	}

	return nil, fmt.Errorf("image not found: %s", src)
}

func readZipFileAll(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func cleanPath(p string) string {
	parts := strings.Split(p, "/")
	var out []string
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, part)
		}
	}
	return strings.Join(out, "/")
}
