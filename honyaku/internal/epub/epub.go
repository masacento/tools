// Package epub reads and writes EPUB (zip + OPF).
// It preserves spine order, the manifest, and the original order of all
// entries for repacking.
package epub

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	xmlpath "path"
	"slices"
	"strings"
	"time"
)

// Item is a manifest <item>.
type Item struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

// Itemref is a spine <itemref>.
type Itemref struct {
	IDRef  string `xml:"idref,attr"`
	Linear string `xml:"linear,attr"`
}

// Meta is a metadata <meta>. Accepts both name form (legacy) and
// property form (EPUB 3).
type Meta struct {
	Name     string `xml:"name,attr"`
	Property string `xml:"property,attr"`
	Content  string `xml:"content,attr"`
	Text     string `xml:",chardata"`
}

// OPF is the parsed content.opf.
type OPF struct {
	Path     string `json:"path"` // path within the zip (e.g. OEBPS/content.opf)
	Dir      string `json:"dir"`  // directory of the OPF (e.g. OEBPS)
	Version  string `xml:"version,attr"`
	UniqueID string `xml:"unique-identifier,attr"`
	Metadata struct {
		Language  []string `xml:"language"`
		Title     []string `xml:"title"`
		Creator   []string `xml:"creator"`
		Publisher []string `xml:"publisher"`
		Metas     []Meta   `xml:"meta"`
	} `xml:"metadata"`
	Manifest []Item `xml:"manifest>item"`
	Spine    struct {
		Toc      string    `xml:"toc,attr"`
		Itemrefs []Itemref `xml:"itemref"`
	} `xml:"spine"`
}

// Entry is a single zip entry. Kept to reproduce the original order and
// compression when repacking.
type Entry struct {
	Name    string    `json:"name"`
	Method  uint16    `json:"method"`
	ModTime time.Time `json:"mod_time"`
	Data    []byte    `json:"-"`
}

// Book is the entire opened epub.
type Book struct {
	OPF     OPF
	Entries []Entry // original zip order (first is mimetype)

	hrefIndex map[string]string // href (relative to OPF) → path within zip
}

type containerXML struct {
	Rootfiles struct {
		Rootfile struct {
			FullPath  string `xml:"full-path,attr"`
			MediaType string `xml:"media-type,attr"`
		} `xml:"rootfile"`
	} `xml:"rootfiles"`
}

// Open opens an epub file and parses the OPF.
func Open(path string) (*Book, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf("epub を開けない: %w", err)
	}
	defer r.Close()

	b := &Book{hrefIndex: map[string]string{}}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			return nil, fmt.Errorf("%s を読めない: %w", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("%s を読めない: %w", f.Name, err)
		}
		b.Entries = append(b.Entries, Entry{
			Name:    f.Name,
			Method:  f.Method,
			ModTime: f.Modified,
			Data:    data,
		})
	}

	var container containerXML
	if err := b.parse("META-INF/container.xml", &container); err != nil {
		return nil, err
	}
	opfPath := container.Rootfiles.Rootfile.FullPath
	if opfPath == "" {
		return nil, fmt.Errorf("container.xml に rootfile がない")
	}
	var opf OPF
	if err := b.parse(opfPath, &opf); err != nil {
		return nil, fmt.Errorf("OPF を解析できない: %w", err)
	}
	opf.Path = opfPath
	opf.Dir = xmlpath.Dir(opfPath)
	b.OPF = opf

	for _, item := range opf.Manifest {
		b.hrefIndex[item.Href] = normalize(xmlpath.Join(opf.Dir, item.Href))
	}
	return b, nil
}

func (b *Book) parse(name string, v any) error {
	for _, e := range b.Entries {
		if e.Name != name {
			continue
		}
		if err := xml.Unmarshal(e.Data, v); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	return fmt.Errorf("%s が epub 内にない", name)
}

// HrefPath resolves an OPF-relative href to a path within the zip.
func (b *Book) HrefPath(href string) (string, bool) {
	p, ok := b.hrefIndex[href]
	return p, ok
}

// ContentPaths returns the zip paths of spine content (XHTML) in spine order.
func (b *Book) ContentPaths() []string {
	ids := map[string]Item{}
	for _, item := range b.OPF.Manifest {
		ids[item.ID] = item
	}
	var out []string
	for _, ref := range b.OPF.Spine.Itemrefs {
		item, ok := ids[ref.IDRef]
		if !ok {
			continue
		}
		if !strings.Contains(item.MediaType, "html") {
			continue
		}
		out = append(out, normalize(xmlpath.Join(b.OPF.Dir, item.Href)))
	}
	return out
}

// NavPath returns the path of the EPUB 3 nav (properties="nav").
func (b *Book) NavPath() (string, bool) {
	for _, item := range b.OPF.Manifest {
		if hasToken(item.Properties, "nav") {
			return normalize(xmlpath.Join(b.OPF.Dir, item.Href)), true
		}
	}
	return "", false
}

// NCXPath returns the path of the NCX pointed to by the spine toc attribute.
func (b *Book) NCXPath() (string, bool) {
	if b.OPF.Spine.Toc == "" {
		return "", false
	}
	for _, item := range b.OPF.Manifest {
		if item.ID == b.OPF.Spine.Toc {
			return normalize(xmlpath.Join(b.OPF.Dir, item.Href)), true
		}
	}
	return "", false
}

// Data returns the content of a zip path.
func (b *Book) Data(name string) ([]byte, bool) {
	name = normalize(name)
	for _, e := range b.Entries {
		if normalize(e.Name) == name {
			return e.Data, true
		}
	}
	return nil, false
}

// SetData replaces the content of a zip path (for writing back translations).
// Adds the entry if it does not exist.
func (b *Book) SetData(name string, data []byte) {
	name = normalize(name)
	for i := range b.Entries {
		if normalize(b.Entries[i].Name) == name {
			b.Entries[i].Data = data
			return
		}
	}
	b.Entries = append(b.Entries, Entry{Name: name, Method: zip.Deflate, Data: data})
}

// Save writes the epub to w. mimetype is stored first, uncompressed (an OCF requirement).
func (b *Book) Save(w io.Writer) error {
	zw := zip.NewWriter(w)
	if mime := b.entry("mimetype"); mime != nil {
		hdr := &zip.FileHeader{Name: "mimetype", Method: zip.Store}
		fw, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		if _, err := fw.Write(mime.Data); err != nil {
			return err
		}
	}
	for i := range b.Entries {
		if b.Entries[i].Name == "mimetype" {
			continue
		}
		if err := b.writeEntry(zw, b.Entries[i]); err != nil {
			return err
		}
	}
	return zw.Close()
}

func (b *Book) entry(name string) *Entry {
	for i := range b.Entries {
		if b.Entries[i].Name == name {
			return &b.Entries[i]
		}
	}
	return nil
}

func (b *Book) writeEntry(zw *zip.Writer, e Entry) error {
	hdr := &zip.FileHeader{Name: e.Name, Method: e.Method}
	hdr.Modified = e.ModTime
	fw, err := zw.CreateHeader(hdr)
	if err != nil {
		return err
	}
	_, err = fw.Write(e.Data)
	return err
}

func normalize(p string) string {
	return xmlpath.Clean("/" + p)[1:]
}

func hasToken(s, tok string) bool {
	return slices.Contains(strings.Fields(s), tok)
}
