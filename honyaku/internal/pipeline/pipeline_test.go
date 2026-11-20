package pipeline_test

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/masacento/honyaku/internal/chunker"
	"github.com/masacento/honyaku/internal/docmodel"
	"github.com/masacento/honyaku/internal/epub"
	"github.com/masacento/honyaku/internal/pipeline"
	"github.com/masacento/honyaku/internal/translate"
	"github.com/masacento/honyaku/internal/usage"
	"github.com/masacento/honyaku/internal/workspace"
)

// fakeLLM is a deterministic LLM for e2e tests. It parses the numbered blocks
// from the prompt and returns a translated JSON with token pairs preserved.
type fakeLLM struct {
	calls int
}

var blockRx = regexp.MustCompile(`(?s)\[(\d+)\] \((\w+)\)\n(.*?)(?:\n\n|\z)`)

func (f *fakeLLM) Complete(_ context.Context, req translate.CompletionRequest) (string, usage.Usage, error) {
	f.calls++
	var sb strings.Builder
	sb.WriteString(`{"blocks":[`)
	ms := blockRx.FindAllStringSubmatch(req.User, -1)
	if len(ms) == 0 {
		return "", usage.Usage{}, fmt.Errorf("fake: ブロックが見つからない")
	}
	for i, m := range ms {
		if i > 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `{"id":%s,"ja":"訳%s"}`, m[1], m[3])
	}
	sb.WriteString(`]}`)
	return sb.String(), usage.Usage{Calls: 1, PromptTokens: 10, CompletionTokens: 5}, nil
}

// buildEpub creates a minimal one-chapter epub for testing.
func buildEpub(t *testing.T, path string) {
	t.Helper()
	chapter := `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Test</title></head><body>
<h1>Chapter One</h1>
<p>First paragraph with <em>emphasis</em>.</p>
<p>Second paragraph.</p>
<h2>A Section</h2>
<p>Third paragraph.<a data-type="indexterm" id="idx1"/></p>
</body></html>`
	files := []struct{ name, content string }{
		{"mimetype", "application/epub+zip"},
		{
			"META-INF/container.xml",
			`<?xml version="1.0"?><container xmlns="urn:oasis:names:tc:opendocument:xmlns:container" version="1.0">` +
				`<rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`,
		},
		{
			"OEBPS/content.opf",
			`<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="id">` +
				`<metadata/><manifest><item id="c1" href="ch01.xhtml" media-type="application/xhtml+xml"/></manifest>` +
				`<spine><itemref idref="c1"/></spine></package>`,
		},
		{"OEBPS/ch01.xhtml", chapter},
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for i, e := range files {
		hdr := &zip.FileHeader{Name: e.name}
		if i == 0 {
			hdr.Method = zip.Store // mimetype must be first and stored
		}
		w, _ := zw.CreateHeader(hdr)
		if _, err := w.Write([]byte(e.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
}

// TestE2E runs unpack → chunk → translate (fake LLM) → writeback → pack.
func TestE2E(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "book.epub")
	buildEpub(t, src)

	work := filepath.Join(dir, "work")
	book, err := epub.Open(src)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err = workspace.Unpack(book, src, work); err != nil {
		t.Fatalf("unpack: %v", err)
	}

	llm := &fakeLLM{}
	err = pipeline.Run(context.Background(), translate.Config{}, pipeline.Options{
		Work:        work,
		Concurrency: 2,
		LLM:         llm,
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if llm.calls == 0 {
		t.Error("LLM が呼ばれていない")
	}

	// ja/ must contain the translated DOM with structure and tokens preserved.
	ja, err := os.ReadFile(filepath.Join(work, "ja", "OEBPS", "ch01.xhtml"))
	if err != nil {
		t.Fatalf("ja file: %v", err)
	}
	s := string(ja)
	for _, want := range []string{
		"訳Chapter One",
		"訳First paragraph with <em>emphasis</em>.",
		"訳Third paragraph.",
		`data-type="indexterm"`, // keep anchor preserved
	} {
		if !strings.Contains(s, want) {
			t.Errorf("ja に %q が無い", want)
		}
	}
	if strings.Contains(s, "<p>Second paragraph.</p>") {
		t.Errorf("原文が残っている: Second paragraph.")
	}

	// pack must produce a valid epub containing the translated file.
	out := filepath.Join(dir, "out.epub")
	if err = workspace.Pack(work, out); err != nil {
		t.Fatalf("pack: %v", err)
	}
	packed, err := epub.Open(out)
	if err != nil {
		t.Fatalf("packed epub を開けない: %v", err)
	}
	data, ok := packed.Data("OEBPS/ch01.xhtml")
	if !ok {
		t.Fatal("packed epub に ch01.xhtml が無い")
	}
	if !strings.Contains(string(data), "訳Chapter One") {
		t.Error("packed epub に訳文が入っていない")
	}
	if first := packed.Entries[0]; first.Name != "mimetype" {
		t.Errorf("mimetype が先頭でない: %s", first.Name)
	}
}

// flakyLLM returns untranslated English on the first call per chunk, then a
// clean Japanese translation once the prompt carries lint feedback.
type flakyLLM struct{ prompts []string }

var blockRx2 = regexp.MustCompile(`(?s)\[(\d+)\] \((\w+)\)\n(.*?)(?:\n\n|\z)`)

func (f *flakyLLM) Complete(_ context.Context, req translate.CompletionRequest) (string, usage.Usage, error) {
	f.prompts = append(f.prompts, req.User)
	good := strings.Contains(req.User, "前回の訳文に対する検査結果") // feedback present → now return clean output
	var sb strings.Builder
	sb.WriteString(`{"blocks":[`)
	ms := blockRx2.FindAllStringSubmatch(req.User, -1)
	for i, m := range ms {
		if i > 0 {
			sb.WriteString(",")
		}
		ja := "これは問題のない日本語の訳文である。"
		if strings.Contains(m[3], "⟦0⟧") {
			ja = "これは問題のない ⟦0⟧日本語⟦/0⟧ の訳文である。"
		}
		if !good {
			ja = m[3] // untranslated: lint must catch it
		}
		fmt.Fprintf(&sb, `{"id":%s,"ja":%q}`, m[1], ja)
	}
	sb.WriteString(`]}`)
	return sb.String(), usage.Usage{Calls: 1, PromptTokens: 10, CompletionTokens: 5}, nil
}

// TestFixLoop: lint findings during generation trigger a retry with feedback,
// and the loop converges.
func TestFixLoop(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "book.epub")
	buildEpub(t, src)
	work := filepath.Join(dir, "work")
	book, _ := epub.Open(src)
	if err := workspace.Unpack(book, src, work); err != nil {
		t.Fatal(err)
	}
	llm := &flakyLLM{}
	if err := pipeline.Run(context.Background(), translate.Config{}, pipeline.Options{
		Work: work, Concurrency: 1, Retries: 3, LLM: llm,
	}); err != nil {
		t.Fatalf("run: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(work, "chunks", "ch01.xhtml_c0000.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "needs_review") {
		t.Errorf("収束したのに needs_review: %s", b)
	}
	found := false
	for _, p := range llm.prompts {
		if strings.Contains(p, "前回の訳文に対する検査結果") {
			found = true
		}
	}
	if !found {
		t.Error("lint フィードバック付きの再生成が行われていない")
	}
	if _, err := os.Stat(filepath.Join(work, "report.md")); err != nil {
		t.Errorf("report.md が無い: %v", err)
	}
}

// stuckLLM always returns untranslated English: the chunk must be saved as
// needs_review instead of failing the run.
type stuckLLM struct{}

func (s *stuckLLM) Complete(_ context.Context, req translate.CompletionRequest) (string, usage.Usage, error) {
	var sb strings.Builder
	sb.WriteString(`{"blocks":[`)
	ms := blockRx2.FindAllStringSubmatch(req.User, -1)
	for i, m := range ms {
		if i > 0 {
			sb.WriteString(",")
		}
		fmt.Fprintf(&sb, `{"id":%s,"ja":%q}`, m[1], m[3])
	}
	sb.WriteString(`]}`)
	return sb.String(), usage.Usage{Calls: 1, PromptTokens: 10, CompletionTokens: 5}, nil
}

func TestNeedsReview(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "book.epub")
	buildEpub(t, src)
	work := filepath.Join(dir, "work")
	book, _ := epub.Open(src)
	if err := workspace.Unpack(book, src, work); err != nil {
		t.Fatal(err)
	}
	if err := pipeline.Run(context.Background(), translate.Config{}, pipeline.Options{
		Work: work, Concurrency: 1, Retries: 1, LLM: &stuckLLM{},
	}); err != nil {
		t.Fatalf("run: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(work, "chunks", "ch01.xhtml_c0000.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"needs_review": true`) {
		t.Errorf("needs_review が立っていない: %s", b)
	}
	rep, err := os.ReadFile(filepath.Join(work, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rep), "untranslated") {
		t.Errorf("レポートに untranslated が無い:\n%s", rep)
	}
}

// TestUsageAccounting: per-chunk usage is persisted and re-aggregated after
// the fact (interrupted-run safety).
func TestUsageAccounting(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "book.epub")
	buildEpub(t, src)
	work := filepath.Join(dir, "work")
	book, _ := epub.Open(src)
	if err := workspace.Unpack(book, src, work); err != nil {
		t.Fatal(err)
	}
	if err := pipeline.Run(context.Background(), translate.Config{}, pipeline.Options{
		Work: work, Concurrency: 1, LLM: &fakeLLM{},
	}); err != nil {
		t.Fatal(err)
	}
	// simulate an interrupted run: re-aggregate from persisted chunks only
	doc, err := docmodel.Load(filepath.Join(work, "doc.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := pipeline.FinalizeReport(work, chunker.Build(doc, 0, 0), filepath.Join(work, "chunks"), nil); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(work, "usage.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Total, Wasted usage.Usage
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Total.Calls == 0 || got.Total.PromptTokens == 0 || got.Total.CompletionTokens == 0 {
		t.Errorf("usage.json にトークン集計が無い: %s", b)
	}
	rep, err := os.ReadFile(filepath.Join(work, "report.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rep), "入力") || !strings.Contains(string(rep), "トークン") {
		t.Errorf("レポートにトークン集計が無い:\n%s", rep)
	}
}

// forbiddenLLM fails every call with a permanent error (403).
type forbiddenLLM struct{ calls int }

func (f *forbiddenLLM) Complete(_ context.Context, _ translate.CompletionRequest) (string, usage.Usage, error) {
	f.calls++
	return "", usage.Usage{}, &translate.PermanentError{Status: 403, Body: "forbidden"}
}

// TestAbortOnPermanentError: a 403 must abort the whole run without retrying
// every remaining chunk.
func TestAbortOnPermanentError(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "book.epub")
	buildEpub(t, src)
	work := filepath.Join(dir, "work")
	book, _ := epub.Open(src)
	if err := workspace.Unpack(book, src, work); err != nil {
		t.Fatal(err)
	}
	llm := &forbiddenLLM{}
	err := pipeline.Run(context.Background(), translate.Config{}, pipeline.Options{
		Work: work, Concurrency: 1, Retries: 3, LLM: llm,
	})
	if err == nil {
		t.Fatal("403 でエラーにならない")
	}
	var pe *translate.PermanentError
	if !errors.As(err, &pe) {
		t.Fatalf("PermanentError が伝搬していない: %v", err)
	}
	if llm.calls != 1 {
		t.Errorf("403 でリトライせず即終了すべき (calls=%d)", llm.calls)
	}
}
