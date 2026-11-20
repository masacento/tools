// Package lint implements the translation-specific checks (deterministic,
// no LLM): untranslated leftovers, glossary violations and cross-chapter
// inconsistency, length ratio, structure drift, number/unit drift, and
// residual markup. Findings drive the fix loop and the needs_review report.
package lint

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"github.com/masacento/honyaku/internal/chunker"
	"github.com/masacento/honyaku/internal/glossary"
	"github.com/masacento/honyaku/internal/translate"
)

// Rule identifies a lint check.
type Rule string

const (
	Untranslated          Rule = "untranslated"
	GlossaryViolation     Rule = "glossary_violation"
	GlossaryInconsistency Rule = "glossary_inconsistency"
	LengthRatio           Rule = "length_ratio"
	StructureDrift        Rule = "structure_drift"
	NumberUnitDrift       Rule = "number_unit_drift"
	ResidualMarkup        Rule = "residual_markup"
)

// Finding is one lint problem in a single block.
type Finding struct {
	ChunkID string `json:"chunk_id"`
	File    string `json:"file"`
	BlockID string `json:"block_id"`
	Ordinal int    `json:"ordinal"`
	Rule    Rule   `json:"rule"`
	Detail  string `json:"detail"`
}

func (f Finding) String() string {
	return fmt.Sprintf("%s: %s (%s)", f.BlockID, f.Rule, f.Detail)
}

// Expected length ratio bounds (translated runes / source runes). EN→JA
// usually lands around 0.4–0.9; the bounds are wide to keep noise low. The
// short-side check only applies to real prose: short titles and captions
// ("THE CHEMICAL" → 「化学」) legitimately compress far below it.
const (
	minRatio      = 0.25
	maxRatio      = 3.0
	minRatioSrc   = 40 // source runes required before flagging "too short"
	maxLatinRatio = 0.5
	// minRunes skips tiny blocks where ratios are meaningless.
	minRunes = 8
	// latinMinJa is the translation length below which the latin-ratio check
	// is skipped. Short texts legitimately keep Latin (captions, quoted
	// transcription notes, kept terms); a >100-char translation that is still
	// mostly Latin is a real failure. Short untranslated blocks are caught by
	// the near-equal and length-ratio checks instead.
	latinMinJa = 100
	// nearlyEqualMinSrc: the near-equal check only applies to real prose.
	// Short lines (names, titles, "Mark Burgess", "CONTENTS.") legitimately
	// come back unchanged or near-unchanged.
	nearlyEqualMinSrc = 20
)

var (
	tokenMarkRx      = regexp.MustCompile(`⟦/?\d+⟧`)
	tokenNumRx       = regexp.MustCompile(`⟦/(\d+)⟧`)
	tokenPairRx      = regexp.MustCompile(`⟦(\d+)⟧[^⟧]*⟦/\d+⟧`)
	tokenPairInnerRx = regexp.MustCompile(`⟦(\d+)⟧([^⟧]*)⟦/\d+⟧`)
	numberRx         = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	htmlTagRx        = regexp.MustCompile(`<[/a-zA-Z][^>]*>`)
	alnumRx          = regexp.MustCompile(`[^0-9a-z]+`)
)

// Feedback renders findings as bullet lines for the fix-loop prompt.
func Feedback(fs []Finding) string {
	var sb strings.Builder
	for _, f := range fs {
		fmt.Fprintf(&sb, "- [%s] %s: %s\n", f.Rule, f.BlockID, f.Detail)
	}
	return sb.String()
}

// RuleSet maps rule names to a disabled set, rejecting unknown names.
func RuleSet(names []string) (map[Rule]bool, error) {
	out := map[Rule]bool{}
	for _, n := range names {
		switch Rule(n) {
		case Untranslated, GlossaryViolation, GlossaryInconsistency, LengthRatio,
			StructureDrift, NumberUnitDrift, ResidualMarkup:
			out[Rule(n)] = true
		default:
			return nil, fmt.Errorf("不明な lint ルール: %s", n)
		}
	}
	return out, nil
}

// FilterFindings drops findings whose rule is disabled.
func FilterFindings(fs []Finding, disabled map[Rule]bool) []Finding {
	if len(disabled) == 0 {
		return fs
	}
	out := fs[:0]
	for _, f := range fs {
		if !disabled[f.Rule] {
			out = append(out, f)
		}
	}
	return out
}

// plain strips token markers, keeping the inner inline text.
func plain(s string) string {
	return strings.Join(strings.Fields(tokenMarkRx.ReplaceAllString(s, " ")), " ")
}

// LintChunk checks one translated chunk against its source and the glossary
// subset used for it. terms may be nil.
func LintChunk(ch chunker.Chunk, res *translate.Result, terms []*glossary.Term) []Finding {
	var out []Finding
	add := func(ordinal int, rule Rule, format string, args ...any) {
		out = append(out, Finding{
			ChunkID: ch.ID, File: ch.File,
			BlockID: ch.Blocks[ordinal].ID, Ordinal: ch.Blocks[ordinal].Ordinal,
			Rule: rule, Detail: fmt.Sprintf(format, args...),
		})
	}
	for i, b := range ch.Blocks {
		ja, ok := res.Ja[b.Ordinal]
		if !ok {
			add(i, Untranslated, "訳文が欠けている")
			continue
		}
		src, jaP := plain(b.Text), plain(ja)
		srcTokens := tokenNumbers(b.Text)
		jaTokens := tokenNumbers(ja)
		sn, jn := runeCount(src), runeCount(jaP)

		// untranslated
		switch {
		case strings.TrimSpace(jaP) == "":
			add(i, Untranslated, "訳文が空")
		case sn >= nearlyEqualMinSrc && hasLetter(src) && nearlyEqual(src, jaP):
			add(i, Untranslated, "訳文が原文とほぼ一致")
		default:
			// A block carrying a keep-original term legitimately stays in
			// Latin script (author names, titles), so the ratio check is off.
			// Token inner text (URLs, footnote refs) is excluded too: keeping
			// it untranslated is expected.
			if jr := latinRatio(plain(tokenPairRx.ReplaceAllString(ja, " "))); jr > maxLatinRatio && jn >= latinMinJa && !hasKeepOriginal(src, terms) {
				add(i, Untranslated, "ラテン文字率 %.0f%% (訳文 %d 字)", jr*100, jn)
			}
		}

		// length ratio
		if sn >= minRatioSrc && float64(jn)/float64(sn) < minRatio {
			add(i, LengthRatio, "訳文が短すぎる (比 %.2f: 原 %d 字 / 訳 %d 字)", float64(jn)/float64(sn), sn, jn)
		} else if sn >= minRunes && float64(jn)/float64(sn) > maxRatio {
			add(i, LengthRatio, "訳文が長すぎる (比 %.2f: 原 %d 字 / 訳 %d 字)", float64(jn)/float64(sn), sn, jn)
		}

		// structure drift: inline token coverage. Tokens with empty inner
		// text (Keep anchors: index terms, empty <a/>) carry nothing to
		// translate, so dropping them is fine and they are not required.
		if missing := diffCounts(requiredTokens(b.Text), jaTokens); len(missing) > 0 {
			add(i, StructureDrift, "インライントークン %s が訳文に無い", joinInts(missing))
		}

		// residual markup
		if m := htmlTagRx.FindString(ja); m != "" {
			add(i, ResidualMarkup, "タグらしき残骸 %q", m)
		}
		for n := range jaTokens {
			if _, ok := srcTokens[n]; !ok {
				add(i, ResidualMarkup, "原文に無いトークン ⟦/%d⟧", n)
			}
		}
		if opens := strings.Count(ja, "⟦"); opens%2 != 0 {
			add(i, ResidualMarkup, "トークン対が壊れている (⟦ が %d 個)", opens)
		}

		// number/unit drift: spelled-out numbers, scales and month names are
		// normalized on the source side (digits are correct Japanese style);
		// single digits are ignored (too context-dependent). Scales must run
		// before plain number words ("one hundred" is a scale, not 1 + skip).
		if missing, extra := diffNumbers(normalizeNumberWords(normalizeScales(normalizeMonths(src))), jaP); len(missing)+len(extra) > 0 {
			add(i, NumberUnitDrift, "数値の不一致: 訳文に無い %s / 原文に無い %s", missing, extra)
		}

		// glossary violations
		for _, t := range terms {
			if t.Ja == "" && !t.KeepOriginal {
				continue
			}
			if !termOccurs(src, t) {
				continue
			}
			if t.KeepOriginal {
				if !strings.Contains(strings.ToLower(jaP), strings.ToLower(t.Display)) {
					add(i, GlossaryViolation, "用語 %q は原綴りを保持するはずが訳文に無い", t.Display)
				}
				continue
			}
			if !strings.Contains(jaP, t.Ja) {
				add(i, GlossaryViolation, "用語 %q → %q が訳文に使われていない", t.Display, t.Ja)
			}
		}
	}
	return out
}

// GlossaryConsistency is the global pass: for a term with a decided rendering
// that appears in more than one file, a block whose translation contains
// neither the rendering nor the original surface means the book renders the
// same term inconsistently.
func GlossaryConsistency(chunks []chunker.Chunk, results map[string]*translate.Result, g *glossary.Glossary) []Finding {
	if g == nil {
		return nil
	}
	var out []Finding
	for _, t := range g.Sorted() {
		if t.Ja == "" || t.KeepOriginal {
			continue
		}
		files := map[string]bool{}
		for _, ch := range chunks {
			res := results[ch.ID]
			if res == nil {
				continue
			}
			for _, b := range ch.Blocks {
				if termOccurs(plain(b.Text), t) {
					files[ch.File] = true
					jaP := plain(res.Ja[b.Ordinal])
					if !strings.Contains(jaP, t.Ja) && !strings.Contains(strings.ToLower(jaP), strings.ToLower(t.Display)) {
						out = append(out, Finding{
							ChunkID: ch.ID, File: ch.File,
							BlockID: b.ID, Ordinal: b.Ordinal,
							Rule:   GlossaryInconsistency,
							Detail: fmt.Sprintf("用語 %q → %q: 他章と訳語が揃っていない", t.Display, t.Ja),
						})
					}
				}
			}
		}
		if len(files) < 2 { // single-file terms cannot show cross-chapter drift
			out = filterRule(out, t, GlossaryInconsistency)
		}
	}
	return out
}

func filterRule(fs []Finding, _ *glossary.Term, rule Rule) []Finding {
	var out []Finding
	for _, f := range fs {
		if f.Rule != rule {
			out = append(out, f)
		}
	}
	return out
}

func termOccurs(src string, t *glossary.Term) bool {
	return glossary.Match(src, singleTermGlossary(t)) != nil
}

func singleTermGlossary(t *glossary.Term) *glossary.Glossary {
	g := glossary.NewGlossary()
	g.Put(glossary.Term{Surface: t.Surface, Display: t.Display})
	return g
}

// tokenNumbers maps token numbers appearing as closing markers ⟦/n⟧ to true.
func tokenNumbers(s string) map[int]bool {
	out := map[int]bool{}
	for _, m := range tokenNumRx.FindAllStringSubmatch(s, -1) {
		out[atoi(m[1])] = true
	}
	return out
}

// requiredTokens maps token numbers of pairs that carry inner text — those
// must survive into the translation. Empty pairs (Keep anchors) are optional.
func requiredTokens(s string) map[int]bool {
	out := map[int]bool{}
	for _, m := range tokenPairInnerRx.FindAllStringSubmatch(s, -1) {
		if strings.TrimSpace(m[2]) != "" {
			out[atoi(m[1])] = true
		}
	}
	return out
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// diffCounts returns token numbers present in a but missing from b.
func diffCounts(a, b map[int]bool) []int {
	var out []int
	for n := range a {
		if !b[n] {
			out = append(out, n)
		}
	}
	sort.Ints(out)
	return out
}

func joinInts(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = fmt.Sprintf("⟦/%d⟧", n)
	}
	return strings.Join(parts, " ")
}

// diffNumbers compares the multisets of numbers in source and translation.
// Single digits are ignored on both sides.
func diffNumbers(src, ja string) (missing, extra []string) {
	cs, cj := countNumbers(src), countNumbers(ja)
	for n, c := range cs {
		if cj[n] < c && !singleDigit(n) {
			missing = append(missing, n)
		}
	}
	for n, c := range cj {
		if cs[n] < c && !singleDigit(n) {
			extra = append(extra, n)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 4 {
		missing = append(missing[:4], "…")
	}
	if len(extra) > 4 {
		extra = append(extra[:4], "…")
	}
	return missing, extra
}

func singleDigit(n string) bool {
	return len(n) == 1
}

func countNumbers(s string) map[string]int {
	out := map[string]int{}
	for _, m := range numberRx.FindAllString(s, -1) {
		out[m]++
	}
	return out
}

// nearlyEqual compares source and translation ignoring case, punctuation and
// whitespace.
func nearlyEqual(a, b string) bool {
	na := alnumRx.ReplaceAllString(strings.ToLower(a), "")
	nb := alnumRx.ReplaceAllString(strings.ToLower(b), "")
	return na != "" && na == nb
}

// hasLetter reports whether s contains any unicode letter (pure-number
// blocks like "1908" cannot be "untranslated" in a meaningful way).
func hasLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// latinRatio is the share of letters that are latin.
func latinRatio(s string) float64 {
	latin, total := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			total++
			if r < unicode.MaxLatin1 {
				latin++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(latin) / float64(total)
}

// monthRx / months: capitalized English month names (and abbreviations) map
// to month numbers, so date translations like "December 26, 1912" →
// "1912年12月26日" do not count as number drift. Lowercase and "May" are
// deliberately excluded: they collide with ordinary words (modal "may",
// verb "march" at sentence start).
var (
	monthRx = regexp.MustCompile(`\b(January|February|March|April|June|July|August|September|October|November|December|Jan\.|Feb\.|Mar\.|Apr\.|Jun\.|Jul\.|Aug\.|Sep\.|Sept\.|Oct\.|Nov\.|Dec\.)`)
	months  = map[string]int{
		"January": 1, "February": 2, "March": 3, "April": 4, "June": 6, "July": 7,
		"August": 8, "September": 9, "October": 10, "November": 11, "December": 12,
		"Jan": 1, "Feb": 2, "Mar": 3, "Apr": 4, "Jun": 6, "Jul": 7,
		"Aug": 8, "Sep": 9, "Sept": 9, "Oct": 10, "Nov": 11, "Dec": 12,
	}
)

func normalizeMonths(s string) string {
	return monthRx.ReplaceAllStringFunc(s, func(m string) string {
		key := strings.TrimSuffix(m, ".")
		return fmt.Sprintf(" %d ", months[key])
	})
}

// numberWordRx matches spelled-out numbers below one hundred — cardinals,
// ordinals ("twelfth" → 12分の1), and fraction words ("quarter" → 4分の1) —
// including hyphenated compounds ("eighty-seven"). Translating them into
// digits is correct Japanese style, so the source side is normalized.
var (
	tensWord     = `(?:twenty|thirty|forty|fifty|sixty|seventy|eighty|ninety)`
	unitWord     = `(?:one|two|three|four|five|six|seven|eight|nine)`
	numberWordRx = regexp.MustCompile(`(?i)\b(?:ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|` +
		tensWord + `(?:[-` + "\u00a0" + ` ]` + unitWord + `)?|` + unitWord + `|` +
		`tenth|eleventh|twelfth|thirteenth|fourteenth|fifteenth|sixteenth|seventeenth|eighteenth|nineteenth|` +
		`twentieth|thirtieth|fortieth|fiftieth|sixtieth|seventieth|eightieth|ninetieth|` +
		`hundredth|thousandth|half|third|quarter|fourth|fifth|sixth|seventh|eighth|ninth)\b`)
	units   = map[string]int{"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8, "nine": 9}
	tensis  = map[string]int{"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60, "seventy": 70, "eighty": 80, "ninety": 90}
	teensis = map[string]int{"ten": 10, "eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
		"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19}
	// ordinals and fraction words: "the twelfth part" → 12分の1, "a quarter"
	// → 4分の1 (the denominator is what shows up as a digit in Japanese).
	ordinals = map[string]int{
		"tenth": 10, "eleventh": 11, "twelfth": 12, "thirteenth": 13, "fourteenth": 14,
		"fifteenth": 15, "sixteenth": 16, "seventeenth": 17, "eighteenth": 18, "nineteenth": 19,
		"twentieth": 20, "thirtieth": 30, "fortieth": 40, "fiftieth": 50, "sixtieth": 60,
		"seventieth": 70, "eightieth": 80, "ninetieth": 90, "hundredth": 100, "thousandth": 1000,
		"half": 2, "third": 3, "quarter": 4, "fourth": 4, "fifth": 5,
		"sixth": 6, "seventh": 7, "eighth": 8, "ninth": 9,
	}
)

// scaleRx matches "[multiplier] hundred/thousand/million". Japanese renders
// these with digits + 万/千 ("a million dollars" → 100万ドール), so the source
// side is normalized to the digits the Japanese text will show.
var (
	scaleRx  = regexp.MustCompile(`(?i)\b(a|` + unitWord + `|ten|eleven|twelve|thirteen|fourteen|fifteen|sixteen|seventeen|eighteen|nineteen|` + tensWord + `(?:[-` + "\u00a0" + ` ]` + unitWord + `)?)?(?:[-` + "\u00a0" + ` ])*(hundred|thousand|million)(?:st|nd|rd|th)?\b`)
	wordToN  = map[string]int{}
	scaleMul = map[string]int{"hundred": 100, "thousand": 1000, "million": 100} // million is ×100: ja renders it as 万
)

func init() {
	wordToN["a"] = 1
	for w, n := range units {
		wordToN[w] = n
	}
	for w, n := range teensis {
		wordToN[w] = n
	}
	for w, n := range tensis {
		wordToN[w] = n
	}
}

func normalizeScales(s string) string {
	return scaleRx.ReplaceAllStringFunc(s, func(m string) string {
		groups := scaleRx.FindStringSubmatch(m)
		n := 1
		if groups[1] != "" {
			var ok bool
			if n, ok = wordToN[strings.ToLower(groups[1])]; !ok {
				// compound multiplier like "eighty-seven": recurse
				conv := normalizeNumberWords(groups[1])
				if _, err := fmt.Sscanf(conv, " %d ", &n); err != nil {
					return m
				}
			}
		}
		return fmt.Sprintf(" %d ", n*scaleMul[strings.ToLower(groups[2])])
	})
}

func normalizeNumberWords(s string) string {
	return numberWordRx.ReplaceAllStringFunc(s, func(w string) string {
		lw := strings.ToLower(w)
		if n, ok := teensis[lw]; ok {
			return fmt.Sprintf(" %d ", n)
		}
		if n, ok := tensis[lw]; ok {
			return fmt.Sprintf(" %d ", n)
		}
		if n, ok := units[lw]; ok {
			return fmt.Sprintf(" %d ", n)
		}
		if n, ok := ordinals[lw]; ok {
			return fmt.Sprintf(" %d ", n)
		}
		// compound "twenty-two" / "twenty two"
		parts := strings.FieldsFunc(lw, func(r rune) bool { return r == '-' || r == ' ' || r == ' ' })
		if len(parts) == 2 {
			t, u := tensis[parts[0]], units[parts[1]]
			if t > 0 && u > 0 {
				return fmt.Sprintf(" %d ", t+u)
			}
		}
		return w
	})
}

// hasKeepOriginal reports whether a keep-original glossary term occurs in the
// block source.
func hasKeepOriginal(src string, terms []*glossary.Term) bool {
	for _, t := range terms {
		if t.KeepOriginal && termOccurs(src, t) {
			return true
		}
	}
	return false
}

func runeCount(s string) int { return len([]rune(s)) }
