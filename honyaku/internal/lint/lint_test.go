package lint

import (
	"strings"
	"testing"

	"github.com/masacento/honyaku/internal/chunker"
	"github.com/masacento/honyaku/internal/glossary"
	"github.com/masacento/honyaku/internal/translate"
)

func chunk() chunker.Chunk {
	return chunker.Chunk{
		ID:   "ch01.html#c0000",
		File: "OEBPS/ch01.html",
		Blocks: []chunker.ChunkBlock{
			{ID: "ch01.html#b0000", Ordinal: 0, Kind: "p",
				Text: "He kept his promise for 30 years, visiting the old library every week."},
			{ID: "ch01.html#b0001", Ordinal: 1, Kind: "p",
				Text: "She wrote a book about promises, with a ⟦0⟧long chapter⟦/0⟧ on trust."},
		},
	}
}

func result(ja map[int]string) *translate.Result {
	return &translate.Result{ChunkID: "ch01.html#c0000", File: "OEBPS/ch01.html", Ja: ja}
}

func rules(fs []Finding) map[Rule]int {
	out := map[Rule]int{}
	for _, f := range fs {
		out[f.Rule]++
	}
	return out
}

func TestLintChunkClean(t *testing.T) {
	res := result(map[int]string{
		0: "彼は約束を 30 年間守り、毎週その古い図書館を訪れた。",
		1: "彼女は約束についての本を書いた。信頼に関する ⟦0⟧長い章⟦/0⟧ も含まれている。",
	})
	fs := LintChunk(chunk(), res, nil)
	if len(fs) != 0 {
		t.Fatalf("期待: Finding 0 件, got: %v", fs)
	}
}

func TestLintUntranslated(t *testing.T) {
	res := result(map[int]string{
		0: "He kept his promise for 30 years, visiting the old library every week.",
		1: "彼女は本を書いた。⟦0⟧長い章⟦/0⟧ だ。",
	})
	fs := LintChunk(chunk(), res, nil)
	if rules(fs)[Untranslated] != 1 {
		t.Fatalf("untranslated 1 件を期待: %v", fs)
	}
}

func TestLintNearlyEqual(t *testing.T) {
	res := result(map[int]string{
		0: "He kept his promise for 30 years visiting the old library every week!",
		1: "彼女は本を書いた。",
	})
	fs := LintChunk(chunk(), res, nil)
	if rules(fs)[Untranslated] != 1 {
		t.Fatalf("untranslated 1 件を期待: %v", fs)
	}
}

func TestLintLengthRatio(t *testing.T) {
	ch := chunker.Chunk{ID: "c", File: "f", Blocks: []chunker.ChunkBlock{
		{ID: "b0", Ordinal: 0, Kind: "p", Text: "Run, run, run!"},
		{ID: "b1", Ordinal: 1, Kind: "p",
			Text: "He kept his promise for 30 years, visiting the old library every week."},
	}}
	res := result(map[int]string{
		0: "走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。走る。",
		1: "彼は 30 年約束を守った。",
	})
	fs := LintChunk(ch, res, nil)
	r := rules(fs)
	if r[LengthRatio] != 2 {
		t.Fatalf("length_ratio 2 件 (長い/短い) を期待: %v", fs)
	}
}

func TestLintStructureDriftAndResidualMarkup(t *testing.T) {
	res := result(map[int]string{
		0: "彼は約束を 30 年間守り、毎週その古い図書館を訪れた。",
		1: "彼女は本を書いた。トークンが落ちている。",
	})
	fs := LintChunk(chunk(), res, nil)
	if rules(fs)[StructureDrift] != 1 {
		t.Fatalf("structure_drift 1 件を期待: %v", fs)
	}
	res = result(map[int]string{
		0: "彼は約束を 30 年間守り、毎週その古い図書館を訪れた。",
		1: "彼女は ⟦0⟧長い章⟦/0⟧ を書いた <em>タグ残骸</em>。",
	})
	fs = LintChunk(chunk(), res, nil)
	if rules(fs)[ResidualMarkup] != 1 {
		t.Fatalf("residual_markup 1 件を期待: %v", fs)
	}
}

func TestLintNumberDrift(t *testing.T) {
	res := result(map[int]string{
		0: "彼は約束を 25 年間守り、毎週その古い図書館を訪れた。",
		1: "彼女は ⟦0⟧長い章⟦/0⟧ を書いた。",
	})
	fs := LintChunk(chunk(), res, nil)
	if rules(fs)[NumberUnitDrift] != 1 {
		t.Fatalf("number_unit_drift 1 件を期待: %v", fs)
	}
}

func TestLintGlossaryViolation(t *testing.T) {
	g := glossary.NewGlossary()
	g.Put(glossary.Term{Surface: "promise", Display: "promise", Ja: "約束"})
	terms := glossary.Match("promise", g)
	res := result(map[int]string{
		0: "彼は誓いを 30 年間守り、毎週その古い図書館を訪れた。",
		1: "彼女は ⟦0⟧長い章⟦/0⟧ を書いた。",
	})
	fs := LintChunk(chunk(), res, terms)
	if rules(fs)[GlossaryViolation] != 1 {
		t.Fatalf("glossary_violation 1 件を期待: %v", fs)
	}
	// keep_original: the surface must survive
	g.Put(glossary.Term{Surface: "promise", Display: "promise", KeepOriginal: true})
	terms = glossary.Match("promise", g)
	fs = LintChunk(chunk(), res, terms)
	if rules(fs)[GlossaryViolation] != 1 {
		t.Fatalf("keep_original 違反 1 件を期待: %v", fs)
	}
}

func TestFeedback(t *testing.T) {
	fs := []Finding{{BlockID: "ch01.html#b0000", Rule: LengthRatio, Detail: "短すぎ"}}
	got := Feedback(fs)
	if got != "- [length_ratio] ch01.html#b0000: 短すぎ\n" {
		t.Fatalf("想定外の出力: %q", got)
	}
}

func TestNormalizeMonths(t *testing.T) {
	// "December 26, 1912" → 1912年12月26日 must not fire; lowercase/modal
	// "may" must NOT be treated as the month May.
	got := normalizeMonths("on December 26, 1912 you may see it")
	if !strings.Contains(got, " 12 ") || strings.Contains(got, " 5 ") {
		t.Fatalf("normalizeMonths: %q", got)
	}
}

func TestNormalizeNumberWords(t *testing.T) {
	for in, want := range map[string]string{
		"eighty-seven cents":    " 87  cents",
		"twenty-two years old":  " 22  years old",
		"Twenty dollars a week": " 20  dollars a week",
		"within forty minutes":  "within  40  minutes",
		"a million dollars":     "a million dollars", // out of scope, left alone
		"one two at a time":     " 1   2  at a time",
	} {
		if got := normalizeNumberWords(in); got != want {
			t.Errorf("normalizeNumberWords(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeScales(t *testing.T) {
	got := normalizeScales(normalizeNumberWords("a million dollars a year, eight dollars a week"))
	for _, want := range []string{" 100 ", " 8 "} {
		if !strings.Contains(got, want) {
			t.Errorf("normalizeScales に %q が無い: %q", want, got)
		}
	}
	if strings.Contains(got, "million") {
		t.Errorf("million が正規化されていない: %q", got)
	}
}

func TestDiffNumbersIgnoresSingleDigits(t *testing.T) {
	missing, extra := diffNumbers("$1.87 and 22", "1.87")
	if len(missing) != 1 || missing[0] != "22" || len(extra) != 0 {
		t.Fatalf("missing=%v extra=%v", missing, extra)
	}
}

func TestLatinRatioExcludesTokenInners(t *testing.T) {
	// a kept URL inside a token must not push the latin ratio up
	ja := "⟦0⟧Other information⟦/0⟧: ⟦1⟧www.gutenberg.org/ebooks/7256⟦/1⟧"
	jaP := plain(ja)
	if r := latinRatio(plain(tokenPairRx.ReplaceAllString(ja, " "))); r > maxLatinRatio {
		t.Fatalf("token inner を除けば latin 率は下がるはず: %.2f (jaP=%q)", r, jaP)
	}
}

func TestOrdinalsAndScales(t *testing.T) {
	// "the twelfth part of an ounce" → 12分の1, "one hundred parts" → 100部
	src := "the twelfth part of an ounce; the composition of one hundred parts of atmospheric air"
	n := normalizeNumberWords(normalizeScales(src))
	for _, want := range []string{" 12 ", " 100 "} {
		if !strings.Contains(n, want) {
			t.Errorf("%q が無い: %q", want, n)
		}
	}
}

func TestShortBlocksNotRatioFlagged(t *testing.T) {
	// "THE CHEMICAL" → 「化学」 is a fine translation
	ch := chunker.Chunk{ID: "c", File: "f", Blocks: []chunker.ChunkBlock{
		{ID: "b0", Ordinal: 0, Kind: "h2", Text: "THE CHEMICAL"},
	}}
	fs := LintChunk(ch, result(map[int]string{0: "化学"}), nil)
	for _, f := range fs {
		if f.Rule == LengthRatio || f.Rule == Untranslated {
			t.Errorf("短い見出しに誤検知: %v", f)
		}
	}
}

func TestPureNumberSrcNotUntranslated(t *testing.T) {
	// "1908" → 「1908」 is fine
	ch := chunker.Chunk{ID: "c", File: "f", Blocks: []chunker.ChunkBlock{
		{ID: "b0", Ordinal: 0, Kind: "p", Text: "1908"},
	}}
	fs := LintChunk(ch, result(map[int]string{0: "1908"}), nil)
	if len(fs) != 0 {
		t.Errorf("純数値ブロックに誤検知: %v", fs)
	}
}

func TestEmptyTokensOptional(t *testing.T) {
	// Keep anchors (⟦n⟧⟦/n⟧ with no inner text) may be dropped: only
	// content tokens are required.
	ch := chunker.Chunk{ID: "c", File: "f", Blocks: []chunker.ChunkBlock{
		{ID: "b0", Ordinal: 0, Kind: "p",
			Text: "A term.⟦0⟧⟦/0⟧ And a note with an ⟦1⟧emphasis⟦/1⟧."},
	}}
	res := result(map[int]string{0: "用語である。⟦1⟧強調⟦/1⟧を含む注記。"})
	fs := LintChunk(ch, res, nil)
	for _, f := range fs {
		if f.Rule == StructureDrift || f.Rule == ResidualMarkup {
			t.Errorf("空トークンの欠落を誤検知: %v", f)
		}
	}
	// a dropped content token is still an error
	res = result(map[int]string{0: "用語である。注記。"})
	fs = LintChunk(ch, res, nil)
	if rules(fs)[StructureDrift] != 1 {
		t.Fatalf("content token 欠落は検知すべき: %v", fs)
	}
}
