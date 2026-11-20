// output.go applies profile.Output settings (writing mode, page progression,
// font) to the EPUB entries at pack time: a <style> block is injected into
// every content document and page-progression-direction is added to the OPF
// spine.
package workspace

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/masacento/honyaku/internal/epub"
	"github.com/masacento/honyaku/internal/profile"
)

var closeHeadRx = regexp.MustCompile(`(?i)</head\s*>`)
var spineTagRx = regexp.MustCompile(`(?i)(<spine\b)([^>]*)(>)`)

// ApplyOutput mutates the book entries according to the output settings.
// A no-op when nothing is set.
func ApplyOutput(book *epub.Book, o profile.Output) error {
	if o.WritingMode == "" && o.Direction == "" && o.Font == "" {
		return nil
	}
	if err := validate(o); err != nil {
		return err
	}
	var css strings.Builder
	if o.WritingMode != "" {
		fmt.Fprintf(&css, "html { writing-mode: %s; }\n", o.WritingMode)
	}
	if o.Font != "" {
		fmt.Fprintf(&css, "body { font-family: %s; }\n", o.Font)
	}
	if css.Len() > 0 {
		style := "<style>\n" + css.String() + "</style>"
		for i := range book.Entries {
			name := book.Entries[i].Name
			if !isContentDoc(name) {
				continue
			}
			data := book.Entries[i].Data
			loc := closeHeadRx.FindIndex(data)
			if loc == nil {
				continue // no </head>: leave the document untouched
			}
			var buf bytes.Buffer
			buf.Grow(len(data) + len(style))
			buf.Write(data[:loc[0]])
			buf.WriteString(style)
			buf.Write(data[loc[0]:])
			book.Entries[i].Data = buf.Bytes()
		}
	}
	if o.Direction != "" {
		if err := setSpineDirection(book, o.Direction); err != nil {
			return err
		}
	}
	return nil
}

func validate(o profile.Output) error {
	switch o.WritingMode {
	case "", "horizontal-tb", "vertical-rl", "vertical-lr":
	default:
		return fmt.Errorf("output.writing_mode が不正: %s", o.WritingMode)
	}
	switch o.Direction {
	case "", "ltr", "rtl":
	default:
		return fmt.Errorf("output.direction が不正: %s", o.Direction)
	}
	return nil
}

// isContentDoc reports whether a zip entry is an (X)HTML content document.
func isContentDoc(name string) bool {
	l := strings.ToLower(name)
	return strings.HasSuffix(l, ".xhtml") || strings.HasSuffix(l, ".html") || strings.HasSuffix(l, ".htm")
}

// setSpineDirection adds page-progression-direction to the OPF spine unless
// it already declares one.
func setSpineDirection(book *epub.Book, dir string) error {
	opfPath, err := opfPathOf(book)
	if err != nil {
		return err
	}
	for i := range book.Entries {
		if book.Entries[i].Name != opfPath {
			continue
		}
		data := book.Entries[i].Data
		m := spineTagRx.FindSubmatchIndex(data)
		if m == nil {
			return fmt.Errorf("%s に <spine> がない", opfPath)
		}
		attrs := string(data[m[4]:m[5]])
		if strings.Contains(attrs, "page-progression-direction") {
			return nil // already set; keep the original
		}
		var buf bytes.Buffer
		buf.Write(data[:m[2]])
		buf.Write(data[m[2]:m[3]]) // "<spine"
		fmt.Fprintf(&buf, ` page-progression-direction="%s"`, dir)
		buf.Write(data[m[4]:m[5]]) // existing attributes
		buf.Write(data[m[6]:m[7]]) // ">"
		buf.Write(data[m[1]:])     // rest after the full match
		book.Entries[i].Data = buf.Bytes()
		return nil
	}
	return fmt.Errorf("%s が epub 内にない", opfPath)
}

var fullPathRx = regexp.MustCompile(`full-path="([^"]+)"`)

// opfPathOf resolves the OPF zip path from META-INF/container.xml.
func opfPathOf(book *epub.Book) (string, error) {
	if book.OPF.Path != "" {
		return book.OPF.Path, nil
	}
	for _, e := range book.Entries {
		if e.Name != "META-INF/container.xml" {
			continue
		}
		m := fullPathRx.FindSubmatch(e.Data)
		if m == nil {
			return "", fmt.Errorf("container.xml に rootfile がない")
		}
		return string(m[1]), nil
	}
	return "", fmt.Errorf("META-INF/container.xml が epub 内にない")
}
