package docmodel

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

const sampleHTML = `<!DOCTYPE html><html xmlns="http://www.w3.org/1999/xhtml"><head><title>T</title></head><body>
<p>Plain text here.</p>
<p>Text with <em>emphasis</em> and <a href="#x">link</a>.<a data-type="indexterm" id="i1"/></p>
<h1><span class="label">Chapter 1. </span>The Title</h1>
<pre>code block</pre>
</body></html>`

func TestExtractFile(t *testing.T) {
	fd, err := ExtractFile([]byte(sampleHTML), "OEBPS/ch01.html")
	if err != nil {
		t.Fatal(err)
	}
	if len(fd.Blocks) != 3 {
		t.Fatalf("ブロック数 = %d (want 3): %+v", len(fd.Blocks), fd.Blocks)
	}
	b1 := fd.Blocks[1]
	if !strings.Contains(b1.Text, "⟦0⟧emphasis⟦/0⟧") {
		t.Errorf("em トークンが無い: %s", b1.Text)
	}
	if len(b1.Inline) != 3 {
		t.Fatalf("inline 数 = %d (want 3: em, a, 空アンカー)", len(b1.Inline))
	}
	if b1.Inline[0].Keep || b1.Inline[1].Keep {
		t.Errorf("em/a が Keep になっている: %+v", b1.Inline)
	}
	if !b1.Inline[2].Keep {
		t.Errorf("空アンカーが Keep でない: %+v", b1.Inline[2])
	}
	// span is transparent
	if !strings.Contains(fd.Blocks[2].Text, "Chapter 1. The Title") {
		t.Errorf("span が透過でない: %s", fd.Blocks[2].Text)
	}
	// pre is not translatable
	if fd.Blocks[0].Translatable && fd.Blocks[2].Translatable != true {
		t.Errorf("翻訳可否フラグが不正")
	}
}

func TestApplyToFile(t *testing.T) {
	fd, err := ExtractFile([]byte(sampleHTML), "OEBPS/ch01.html")
	if err != nil {
		t.Fatal(err)
	}
	ja := map[int]string{
		0: "ここは翻訳済みの文章である。",
		1: "⟦0⟧強調⟦/0⟧と⟦1⟧リンク⟦/1⟧を含む文。⟦2⟧⟦/2⟧",
		2: "第1章 見出し",
	}
	out, warnings, err := ApplyToFile([]byte(sampleHTML), ja)
	if len(warnings) != 0 {
		t.Fatalf("予期しない警告: %v", warnings)
	}
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		"ここは翻訳済みの文章である。",
		"<em>強調</em>",
		`<a href="#x">リンク</a>`,
		"data-type=\"indexterm\"",
		"第1章 見出し",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("書き戻し結果に %q が無い", want)
		}
	}
	if strings.Contains(s, "emphasis") {
		t.Errorf("原文が残っている: emphasis")
	}
	_ = fd
}

func TestApplyToFileBrokenTokens(t *testing.T) {
	// broken tokens no longer fail the file: the block keeps its original
	// text and a warning is returned.
	out, warnings, err := ApplyToFile([]byte(sampleHTML), map[int]string{1: "トークンを壊した文"})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) == 0 {
		t.Error("トークン欠落の警告が出ていない")
	}
	if !strings.Contains(string(out), "Text with <em>emphasis</em>") {
		t.Error("壊れたブロックが原文のまま残っていない")
	}
}

func TestApplyToFileDroppedKeepToken(t *testing.T) {
	// the model dropped the Keep anchor ⟦2⟧⟦/2⟧: it must be re-appended
	// instead of failing the block.
	out, warnings, err := ApplyToFile([]byte(sampleHTML), map[int]string{
		0: "ここは翻訳済みの文章である。",
		1: "⟦0⟧強調⟦/0⟧と⟦1⟧リンク⟦/1⟧を含む文。",
		2: "第1章 見出し",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("Keep トークン欠落で警告が出た: %v", warnings)
	}
	s := string(out)
	if !strings.Contains(s, `data-type="indexterm"`) {
		t.Error("落とされた Keep アンカーが復元されていない")
	}
	if !strings.Contains(s, "強調") {
		t.Error("本文の訳文が適用されていない")
	}
}

func TestNormalizeSelfClosing(t *testing.T) {
	cases := []struct{ in, want string }{
		{`<span role="doc-pagebreak" id="pg_1"/>`, `<span role="doc-pagebreak" id="pg_1"></span>`},
		{`<a id="fig1-1"/>`, `<a id="fig1-1"></a>`},
		{`<a id="fig1-1" />`, `<a id="fig1-1" ></a>`},
		{`<img src="a.png"/>`, `<img src="a.png"/>`},
		{`<br/>`, `<br/>`},
		{`<a href="#x">link</a>`, `<a href="#x">link</a>`},
		{`<p title="a&gt;b">x</p>`, `<p title="a&gt;b">x</p>`},
	}
	for _, c := range cases {
		if got := string(normalizeSelfClosing([]byte(c.in))); got != c.want {
			t.Errorf("normalizeSelfClosing(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestSelfClosingEmptyMarkerNotDuplicated guards against the HTML5 parser
// treating an empty self-closing marker (<a id="fig1-1"/>) as an open tag.
// Without normalization the anchor swallows the following content and the
// adoption agency algorithm duplicates its id.
func TestSelfClosingEmptyMarkerNotDuplicated(t *testing.T) {
	raw := []byte(`<!DOCTYPE html><html><head><title>t</title></head><body><section>` +
		`<span role="doc-pagebreak" id="pg_1"/>` +
		`<a id="fig1-1"/><img src="a.png"/>` +
		`<p>See <a href="#fig1-1">fig</a> now.</p></section></body></html>`)
	root, err := html.Parse(bytes.NewReader(normalizeSelfClosing(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := html.Render(&buf, root); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if n := strings.Count(out, `id="fig1-1"`); n != 1 {
		t.Errorf("fig1-1 が %d 個ある (want 1): %s", n, out)
	}
	if !strings.Contains(out, `<span role="doc-pagebreak" id="pg_1"></span>`) {
		t.Errorf("pagebreak が正しく展開されていない: %s", out)
	}
	if idx := strings.Index(out, "See"); idx > 0 && !strings.Contains(out[idx-40:idx], "</a>") {
		t.Errorf("空アンカーが本文を巻き込んでいる: %s", out)
	}
}

func TestRewriteBlockPreservesPagebreak(t *testing.T) {
	raw := []byte(`<!DOCTYPE html><html><head><title>t</title></head><body>` +
		`<p>Hello <span role="doc-pagebreak" id="pg_2" aria-label="2" epub:type="pagebreak"/>world.</p>` +
		`</body></html>`)
	out, warnings, err := ApplyToFile(raw, map[int]string{0: "こんにちは世界。"})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("予期しない警告: %v", warnings)
	}
	if !strings.Contains(string(out), `id="pg_2"`) {
		t.Errorf("ページ区切りマーカーが失われた: %s", out)
	}
	if !strings.Contains(string(out), "こんにちは世界。") {
		t.Errorf("訳文が適用されていない: %s", out)
	}
}

func TestSkipFileRx(t *testing.T) {
	skip := map[string]bool{
		"22_references.xhtml": true, "bibliography.xhtml": true, "toc.xhtml": true,
		"ix.html": true, "colophon.xhtml": true, "copyright.html": true,
		"cover.xhtml": true, "index.xhtml": true,
		"acknowledgements.xhtml": true, "acknowledgments.xhtml": true,
		"endnotes.xhtml": true, "notes-ch1.xhtml": true, "20_notes.xhtml": true,
	}
	keep := map[string]bool{
		"ch01.xhtml": true, "preface.xhtml": true,
	}
	for name := range skip {
		if !skipFileRx.MatchString(strings.ToLower(name)) {
			t.Errorf("%s はスキップされるべき", name)
		}
	}
	for name := range keep {
		if skipFileRx.MatchString(strings.ToLower(name)) {
			t.Errorf("%s はスキップされないべき", name)
		}
	}
}
