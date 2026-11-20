// Package docmodel splits chapter XHTML into blocks and handles stable IDs,
// inline tokens, and DOM writeback. It preserves structure and attributes,
// replacing only text (plan B).
//
// Inline elements (em, a, sup, etc.) are extracted as ⟦n⟧…⟦/n⟧ token pairs and
// written back at the token positions after translation. Elements that need no
// translation, such as empty anchors (index terms), are restored as-is via
// tokens marked with the Keep flag.
package docmodel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/net/html"

	"github.com/masacento/honyaku/internal/epub"
)

// Inline is a single inline element within a block.
type Inline struct {
	Token string `json:"token"` // "⟦0⟧"
	Tag   string `json:"tag"`   // em / a / sup / span, etc.
	Text  string `json:"text"`  // original inner text (for prompts and linting)
	Keep  bool   `json:"keep"`  // if true, restore the element as-is without translating
}

// Block is a single unit of translation/inspection (p, h1..h6, li, etc.).
type Block struct {
	ID           string   `json:"id"`               // e.g. "ch01.html#b0007"
	File         string   `json:"file"`             // path within the zip
	Ordinal      int      `json:"ordinal"`          // sequence number within the file
	Kind         string   `json:"kind"`             // p / h1..h6 / li ...
	Text         string   `json:"text"`             // original text including token pairs
	Inline       []Inline `json:"inline,omitempty"` // token mapping table
	Translatable bool     `json:"translatable"`
	Reason       string   `json:"reason,omitempty"` // reason for skipping
}

// FileDoc is the block list for a single spine file.
type FileDoc struct {
	Path   string  `json:"path"`
	Title  string  `json:"title,omitempty"`
	Blocks []Block `json:"blocks"`
}

// Document is the block list for the entire book.
type Document struct {
	Source string    `json:"source"`
	Files  []FileDoc `json:"files"`
}

// isBlockKind reports whether the element is extracted as a block.
func isBlockKind(kind string) bool {
	switch kind {
	case "p", "h1", "h2", "h3", "h4", "h5", "h6",
		"li", "blockquote", "figcaption", "td", "dt", "dd":
		return true
	}
	return false
}

var (
	tokenOpen  = regexp.MustCompile(`⟦(\d+)⟧`)
	tokenPair  = regexp.MustCompile(`⟦(\d+)⟧([^⟧]*)⟦/\d+⟧`)
	skipFileRx = regexp.MustCompile(`^(ix|index|colophon|copyright|cover|toc)|references|bibliography|acknowledg|notes`)
)

// spanTag is the HTML element name for span, a transparent inline wrapper.
const spanTag = "span"

// Extract extracts blocks from the Book in spine order. skipRx (optional,
// nil for the default frontmatter pattern) marks matching files as
// untranslatable by basename. The default also skips reference/bibliography
// sections, which legitimately keep Latin text (author names, book titles).
func Extract(book *epub.Book, source string, skipRx *regexp.Regexp) (*Document, error) {
	if skipRx == nil {
		skipRx = skipFileRx
	}
	doc := &Document{Source: filepath.Base(source)}
	for _, p := range book.ContentPaths() {
		raw, ok := book.Data(p)
		if !ok {
			return nil, fmt.Errorf("spine の %s が epub 内にない", p)
		}
		fd, err := ExtractFile(raw, p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		if skip := skipRx.MatchString(strings.ToLower(filepath.Base(p))); skip {
			for i := range fd.Blocks {
				fd.Blocks[i].Translatable = false
				fd.Blocks[i].Reason = "frontmatter"
			}
		}
		doc.Files = append(doc.Files, *fd)
	}
	return doc, nil
}

// isVoidElement reports whether an HTML element never has content and may
// legitimately be written self-closing. Every other element (span, a, ...)
// must be expanded to an explicit start/end pair before parsing.
func isVoidElement(name string) bool {
	switch name {
	case "area", "base", "br", "col", "embed", "hr", "img", "input",
		"link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

// normalizeSelfClosing rewrites self-closing non-void elements (e.g.
// <span role="doc-pagebreak"/> and <a id="fig1-1"/>) into explicit
// start+end tags. The HTML5 parser used by x/net/html ignores the
// self-closing slash on non-void elements, so without this an empty span or
// anchor becomes an open tag that swallows the following block content,
// producing invalid XHTML and duplicate IDs. XHTML is well-formed XML, so a
// literal '/' before '>' always denotes an empty element.
func normalizeSelfClosing(raw []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(raw))
	for i := 0; i < len(raw); {
		if raw[i] != '<' || i+1 >= len(raw) {
			out.WriteByte(raw[i])
			i++
			continue
		}
		// Leave comments, CDATA, doctype, PIs and end tags untouched.
		switch raw[i+1] {
		case '!', '?', '/':
			out.WriteByte(raw[i])
			i++
			continue
		}
		// Read the tag name.
		j := i + 1
		for j < len(raw) && isNameChar(raw[j]) {
			j++
		}
		name := strings.ToLower(string(raw[i+1 : j]))
		k := tagEnd(raw, j)
		if k < 0 {
			out.Write(raw[i:]) // no '>' found: emit the rest verbatim
			break
		}
		tag := raw[i : k+1]
		if name != "" && !isVoidElement(name) && len(tag) >= 2 && tag[len(tag)-2] == '/' {
			out.Write(tag[:len(tag)-2]) // drop the '/'
			out.WriteString("></")
			out.WriteString(name)
			out.WriteByte('>')
		} else {
			out.Write(tag)
		}
		i = k + 1
	}
	return out.Bytes()
}

func isNameChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' ||
		c == '-' || c == '_' || c == ':' || c == '.'
}

// tagEnd returns the index of the '>' closing the tag starting at from, or -1.
// Quoted attribute values may contain '>' and are skipped.
func tagEnd(raw []byte, from int) int {
	var quote byte
	for k := from; k < len(raw); k++ {
		switch ch := raw[k]; {
		case quote != 0:
			if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == '>':
			return k
		}
	}
	return -1
}

// ExtractFile parses a single file and returns its block list.
func ExtractFile(raw []byte, path string) (*FileDoc, error) {
	root, err := html.Parse(bytes.NewReader(normalizeSelfClosing(raw)))
	if err != nil {
		return nil, err
	}
	fd := &FileDoc{Path: path, Title: titleOf(root)}
	var body *html.Node
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		for d := c.FirstChild; d != nil; d = d.NextSibling {
			if d.Type == html.ElementNode && d.Data == "body" {
				body = d
			}
		}
	}
	if body == nil {
		return fd, nil
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			if isBlockKind(c.Data) && ancestorsOK(c) {
				fd.Blocks = append(fd.Blocks, makeBlock(c, path, len(fd.Blocks)))
			}
			walk(c)
		}
	}
	walk(body)
	return fd, nil
}

// ancestorsOK: nested inner p elements are not extracted (e.g. li > p gives
// priority to the outer element).
func ancestorsOK(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && p.Data == "p" {
			return false
		}
	}
	return true
}

func makeBlock(el *html.Node, file string, ordinal int) Block {
	b := Block{
		File:    file,
		Ordinal: ordinal,
		ID:      fmt.Sprintf("%s#b%04d", filepath.Base(file), ordinal),
		Kind:    el.Data,
	}
	b.Text, b.Inline = extractText(el)
	switch {
	case strings.TrimSpace(stripTokens(b.Text)) == "":
		b.Reason = "empty"
	case hasDescendant(el, "pre") || hasDescendant(el, "code"):
		b.Reason = "code"
	default:
		b.Translatable = true
	}
	return b
}

// extractText extracts a block's content while replacing inline elements with
// token pairs. span is transparent (a decorative wrapper, so its contents
// become plain text).
func extractText(el *html.Node) (string, []Inline) {
	var sb strings.Builder
	var inlines []Inline
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.TextNode:
				sb.WriteString(c.Data)
			case c.Type != html.ElementNode:
				// ignore comments etc.
			case c.Data == spanTag:
				walk(c) // transparent
			case c.Data == "br":
				sb.WriteString(" ")
			default:
				tok := fmt.Sprintf("⟦%d⟧", len(inlines))
				inner := strings.Join(strings.Fields(nodeText(c)), " ")
				inlines = append(inlines, Inline{
					Token: tok,
					Tag:   c.Data,
					Text:  inner,
					Keep:  inner == "",
				})
				sb.WriteString(tok + inner + fmt.Sprintf("⟦/%d⟧", len(inlines)-1))
			}
		}
	}
	walk(el)
	text := strings.Join(strings.Fields(sb.String()), " ")
	for i := range inlines {
		inlines[i].Text = collapseSpace(inlines[i].Text)
	}
	return text, inlines
}

// ApplyToFile applies the translation results (ordinal → translated text) to
// the DOM and returns the serialized XHTML. A block whose translation cannot
// be rewritten (e.g. broken token pairs) is left in the original language and
// reported in the warnings list instead of failing the whole file.
func ApplyToFile(raw []byte, ja map[int]string) ([]byte, []string, error) {
	if len(ja) == 0 {
		return raw, nil, nil
	}
	root, err := html.Parse(bytes.NewReader(normalizeSelfClosing(raw)))
	if err != nil {
		return nil, nil, err
	}
	fd, err := ExtractFile(raw, "x")
	if err != nil {
		return nil, nil, err
	}
	// collect the nodes again in the same walk
	nodes := blockNodes(root)
	var warnings []string
	for ordinal, text := range ja {
		if ordinal >= len(nodes) {
			return nil, nil, fmt.Errorf("block %d が存在しない", ordinal)
		}
		if err := rewriteBlock(nodes[ordinal], fd.Blocks[ordinal], text); err != nil {
			warnings = append(warnings, fmt.Sprintf(
				"block %d: %v (原文のまま残す)", ordinal, err))
			continue
		}
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, root); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), warnings, nil
}

func blockNodes(root *html.Node) []*html.Node {
	var nodes []*html.Node
	var body *html.Node
	var find func(n *html.Node)
	find = func(n *html.Node) {
		if body == nil && n.Type == html.ElementNode && n.Data == "body" {
			body = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(root)
	if body == nil {
		return nil
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode {
				continue
			}
			if isBlockKind(c.Data) && ancestorsOK(c) {
				nodes = append(nodes, c)
			}
			walk(c)
		}
	}
	walk(body)
	return nodes
}

// rewriteBlock replaces a block's content with the translated text. el is the
// original node before rewriting (used to copy inline element attributes).
// Keep tokens (empty anchors) that the translation dropped are re-appended
// as-is; dropping a content token is an error (the caller retries).
func rewriteBlock(el *html.Node, b Block, ja string) error {
	parts, err := splitTranslated(ja, b.Inline)
	if err != nil {
		return err
	}
	present := map[int]bool{}
	for _, p := range parts {
		if p.Inline >= 0 {
			present[p.Inline] = true
		}
	}
	for i := range b.Inline {
		if !present[i] {
			if !b.Inline[i].Keep {
				return fmt.Errorf("トークン ⟦%d⟧ が訳文に無い", i)
			}
			parts = append(parts, part{Inline: i}) // re-append the anchor
		}
	}
	inlines := inlineNodes(el)
	// Page-break markers are empty, invisible spans that carry the print-page
	// id. They are inside the block and are not inline tokens, so they would be
	// dropped when the content is rebuilt. Collect and re-append them (at the
	// end of the block) so the page-list/nav targets stay defined.
	pagebreaks := pagebreakNodes(el)
	// remove all children
	for c := el.FirstChild; c != nil; {
		next := c.NextSibling
		el.RemoveChild(c)
		c = next
	}
	for _, part := range parts {
		if part.Inline < 0 {
			el.AppendChild(&html.Node{Type: html.TextNode, Data: part.Text})
			continue
		}
		if part.Inline >= len(inlines) {
			return fmt.Errorf("トークン ⟦%d⟧ が抽出結果に無い", part.Inline)
		}
		origNode := inlines[part.Inline]
		if b.Inline[part.Inline].Keep {
			el.AppendChild(cloneNode(origNode)) // restore as-is including attributes
			continue
		}
		ne := &html.Node{Type: html.ElementNode, Data: origNode.Data}
		ne.Attr = append(ne.Attr, origNode.Attr...)
		ne.AppendChild(&html.Node{Type: html.TextNode, Data: part.Text})
		el.AppendChild(ne)
	}
	for _, pb := range pagebreaks {
		el.AppendChild(cloneNode(pb))
	}
	return nil
}

// pagebreakNodes collects the empty page-break markers within n (in document
// order). They are identified by role="doc-pagebreak" or epub:type="pagebreak".
func pagebreakNodes(n *html.Node) []*html.Node {
	var out []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if isPagebreak(c) {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(n)
	return out
}

func isPagebreak(n *html.Node) bool {
	if n.Type != html.ElementNode || n.Data != spanTag {
		return false
	}
	for _, a := range n.Attr {
		if (a.Key == "role" && a.Val == "doc-pagebreak") ||
			(a.Key == "epub:type" && a.Val == "pagebreak") ||
			(a.Key == "type" && a.Val == "pagebreak") {
			return true
		}
	}
	return false
}

// inlineNodes collects inline element nodes in the same order as extractText.
func inlineNodes(el *html.Node) []*html.Node {
	var out []*html.Node
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			switch {
			case c.Type == html.ElementNode && c.Data == spanTag:
				walk(c)
			case c.Type == html.ElementNode && c.Data != "br":
				out = append(out, c)
			}
		}
	}
	walk(el)
	return out
}

func cloneNode(n *html.Node) *html.Node {
	m := &html.Node{Type: n.Type, Data: n.Data, Attr: append([]html.Attribute{}, n.Attr...)}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		cm := cloneNode(c)
		m.AppendChild(cm)
	}
	return m
}

type part struct {
	Inline int // -1 means plain text
	Text   string
}

// splitTranslated splits the translated text on token pairs (⟦n⟧…⟦/n⟧).
// A translation without any token pairs is accepted here (Keep-only blocks
// may legitimately lose them); content-token coverage is enforced by
// rewriteBlock.
func splitTranslated(ja string, inlines []Inline) ([]part, error) {
	if len(inlines) == 0 {
		return []part{{Inline: -1, Text: ja}}, nil
	}
	ms := tokenPair.FindAllStringSubmatchIndex(ja, -1)
	opens := len(tokenOpen.FindAllString(ja, -1))
	if len(ms) == 0 {
		return []part{{Inline: -1, Text: ja}}, nil
	}
	if len(ms) != opens {
		return nil, fmt.Errorf("トークン対が壊れている (open=%d pair=%d)", opens, len(ms))
	}
	var out []part
	pos := 0
	for _, m := range ms {
		num := atoiSafe(ja[m[2]:m[3]])
		if num < 0 || num >= len(inlines) {
			return nil, fmt.Errorf("トークン番号 %d が範囲外", num)
		}
		if m[0] > pos {
			out = append(out, part{Inline: -1, Text: ja[pos:m[0]]})
		}
		out = append(out, part{Inline: num, Text: ja[m[4]:m[5]]})
		pos = m[1]
	}
	if pos < len(ja) {
		out = append(out, part{Inline: -1, Text: ja[pos:]})
	}
	return out, nil
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func nodeText(n *html.Node) string {
	var sb strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			sb.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return sb.String()
}

func hasDescendant(n *html.Node, tag string) bool {
	var walk func(n *html.Node) bool
	walk = func(n *html.Node) bool {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == tag {
				return true
			}
			if walk(c) {
				return true
			}
		}
		return false
	}
	return walk(n)
}

func stripTokens(s string) string {
	return tokenOpen.ReplaceAllString(s, "")
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func titleOf(root *html.Node) string {
	var title string
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if title != "" {
			return
		}
		if n.Type == html.ElementNode && n.Data == "title" {
			title = collapseSpace(nodeText(n))
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	return title
}

// Save writes the Document to a JSON file.
func Save(path string, doc *Document) error {
	b, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

// Load reads a Document from a JSON file.
func Load(path string) (*Document, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s を読めない: %w", path, err)
	}
	var doc Document
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s を解釈できない: %w", path, err)
	}
	return &doc, nil
}
