// Package glossary builds and applies the term correspondence table:
// GLiNER2 zero-shot extraction, surface normalization + frequency counting,
// LLM translation decisions, and per-chunk term subsets.
//
// glossary.yml is an artifact meant to be hand-edited: the Decide step never
// overwrites a term the user has already decided (see Merge).
package glossary

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"unicode"

	"github.com/goccy/go-yaml"

	"github.com/masacento/honyaku/internal/usage"
)

// DefaultLabels is the zero-shot label set passed to GLiNER2. Labels are
// deliberately proper-noun-shaped: generic categories like "product" or
// "place" pull in ordinary nouns (comb, couch, store) that need no glossary.
var DefaultLabels = []string{
	"person name", "place name", "organization name",
	"book title", "brand name", "acronym",
}

// Term is one glossary entry.
type Term struct {
	Surface      string `yaml:"surface" json:"surface"`                                 // normalized key (lowercase): matching and merging
	Display      string `yaml:"display,omitempty" json:"display,omitempty"`             // original spelling as found in the text (for display)
	Kind         string `yaml:"kind,omitempty" json:"kind,omitempty"`                   // person name / organization name / ...
	Ja           string `yaml:"ja,omitempty" json:"ja,omitempty"`                       // decided Japanese rendering
	Reading      string `yaml:"reading,omitempty" json:"reading,omitempty"`             // reading of Ja
	Note         string `yaml:"note,omitempty" json:"note,omitempty"`                   // policy note (e.g. first-occurrence spelling)
	KeepOriginal bool   `yaml:"keep_original,omitempty" json:"keep_original,omitempty"` // keep the original spelling untranslated
	Count        int    `yaml:"count" json:"count"`                                     // occurrences in the book
}

// Glossary is a term table keyed by normalized surface.
type Glossary struct {
	Terms map[string]*Term `json:"terms"`
}

// NewGlossary returns an empty glossary.
func NewGlossary() *Glossary {
	return &Glossary{Terms: map[string]*Term{}}
}

// Get returns the entry for a raw (unnormalized) surface, or nil.
func (g *Glossary) Get(surface string) *Term {
	return g.Terms[Normalize(surface)]
}

// Put inserts or updates an entry (keyed by normalized surface). Display
// records the spelling as found in the text, for prompts and readability.
func (g *Glossary) Put(t Term) {
	n := Normalize(t.Surface)
	if n == "" {
		return
	}
	raw := t.Surface
	t.Surface = n
	if ex, ok := g.Terms[n]; ok {
		t.Count += ex.Count
		t.Display = betterDisplay(ex.Display, t.Display)
	}
	if t.Display == "" {
		t.Display = raw
	}
	g.Terms[n] = &t
}

// betterDisplay prefers the more recognizable spelling: a capitalized form
// over a lowercase one, otherwise the first seen.
func betterDisplay(cur, next string) string {
	switch {
	case next == "":
		return cur
	case cur == "":
		return next
	case capitalHead(cur):
		return cur
	case capitalHead(next):
		return next
	}
	return cur
}

func capitalHead(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r)
	}
	return false
}

// Sorted returns entries sorted by descending count, then surface.
func (g *Glossary) Sorted() []*Term {
	out := make([]*Term, 0, len(g.Terms))
	for _, t := range g.Terms {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Surface < out[j].Surface
	})
	return out
}

// Merge folds fresh entries into an existing (possibly hand-edited) glossary.
// Decided fields (Ja, Reading, Note, KeepOriginal, Kind) win over fresh ones;
// counts are always taken from the fresh side.
func (g *Glossary) Merge(fresh *Glossary) {
	for n, f := range fresh.Terms {
		if ex, ok := g.Terms[n]; ok {
			ex.Count = f.Count
			continue // keep the human/previous decision as-is
		}
		g.Terms[n] = f
	}
}

// Save writes glossary.yml (entries sorted by count for readability).
func (g *Glossary) Save(path string) error {
	doc := struct {
		Terms []*Term `yaml:"terms" json:"terms"`
	}{Terms: g.Sorted()}
	b, err := yaml.Marshal(doc)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// LoadGlossary reads glossary.yml.
func LoadGlossary(path string) (*Glossary, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s を読めない: %w", path, err)
	}
	var doc struct {
		Terms []*Term `yaml:"terms" json:"terms"`
	}
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("%s を解釈できない: %w", path, err)
	}
	g := NewGlossary()
	for _, t := range doc.Terms {
		if t.Surface == "" {
			continue
		}
		t.Surface = Normalize(t.Surface)
		g.Terms[t.Surface] = t
	}
	return g, nil
}

// Normalize canonicalizes a surface form: trim, collapse spaces, lowercase,
// strip possessive 's and trailing plural s (long words only).
func Normalize(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ToLower(s)
	s = strings.Trim(s, " .,:;!?\"'()[]")
	if strings.HasSuffix(s, "'s") && len(s) > 3 {
		s = strings.TrimSuffix(s, "'s")
	}
	if strings.HasSuffix(s, "s") && len(s) > 4 && !strings.HasSuffix(s, "ss") {
		s = strings.TrimSuffix(s, "s")
	}
	return s
}

// Completer is the LLM dependency for the Decide step (satisfied by
// translate.NewClient's underlying LLM via the pipeline adapter).
type Completer interface {
	Complete(ctx context.Context, req Prompt) (string, usage.Usage, error)
}

// Prompt is one chat completion request.
type Prompt struct {
	System string
	User   string
}

// Decide asks the LLM to fix Japanese renderings for the candidate terms in a
// single structured-output call. Entries already carrying a Ja are left alone.
func Decide(ctx context.Context, llm Completer, g *Glossary) (usage.Usage, error) {
	var pending []*Term
	for _, t := range g.Sorted() {
		if t.Ja == "" {
			pending = append(pending, t)
		}
	}
	if len(pending) == 0 {
		return usage.Usage{}, nil
	}
	system := `あなたは商業書籍の英日翻訳における訳語選定者である。
与えられた英語の語に対し、書籍全体で一貫して使う日本語の訳語を 1 つ決める。
- 技術用語は業界で定着したカタカナ語・漢字語を優先する
- 人名・書名は原文のまま残すか原綴り併記が妥当なら keep_original を true にする
- 訳し方が文脈で揺れる語には note に方針を書く`
	var sb strings.Builder
	sb.WriteString("次の各語の訳語を決めよ。出力は次の JSON 形式のみ:\n")
	sb.WriteString(`{"terms":[{"surface":"<元の表記>","ja":"<訳語>","reading":"<読み(任意)>","kind":"<分類>","note":"<方針(任意)>","keep_original":false}]}` + "\n\n")
	for _, t := range pending {
		fmt.Fprintf(&sb, "- %s (%s, %d回)\n", t.Surface, t.Kind, t.Count)
	}
	raw, u, err := llm.Complete(ctx, Prompt{System: system, User: sb.String()})
	if err != nil {
		return u, err
	}
	return u, applyDecisions(g, raw)
}

func applyDecisions(g *Glossary, raw string) error {
	m := jsonExtract.FindString(raw)
	if m == "" {
		return fmt.Errorf("JSON が応答に含まれない: %.300s", raw)
	}
	var out struct {
		Terms []Term `json:"terms"`
	}
	if err := json.Unmarshal([]byte(m), &out); err != nil {
		return fmt.Errorf("訳語決定の出力を解釈できない: %w: %.300s", err, raw)
	}
	for _, t := range out.Terms {
		n := Normalize(t.Surface)
		ex, ok := g.Terms[n]
		if !ok || ex.Ja != "" {
			continue // unknown or already decided: never overwrite
		}
		if t.Ja == "" && !t.KeepOriginal {
			continue
		}
		ex.Ja = t.Ja
		ex.Reading = t.Reading
		ex.Note = t.Note
		ex.KeepOriginal = t.KeepOriginal
		if t.Kind != "" {
			ex.Kind = t.Kind
		}
	}
	return nil
}

// Match returns the glossary entries whose surface occurs in text, longest
// surface first. Matching is case-insensitive on ASCII and word-bounded.
func Match(text string, g *Glossary) []*Term {
	lower := strings.ToLower(text)
	var out []*Term
	for _, t := range g.Sorted() {
		if occurs(lower, t.Surface) {
			out = append(out, t)
		}
	}
	return out
}

func occurs(lowerText, surface string) bool {
	if surface == "" {
		return false
	}
	for i := 0; i+len(surface) <= len(lowerText); {
		j := strings.Index(lowerText[i:], surface)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(surface)
		if wordBounded(lowerText, start, end) {
			return true
		}
		i = start + 1
	}
	return false
}

func wordBounded(s string, start, end int) bool {
	if start > 0 {
		if r := runeAt(s, start-1); unicode.IsLetter(r) || r == '-' {
			return false
		}
	}
	if end < len(s) {
		if r := runeAt(s, end); unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func runeAt(s string, i int) rune {
	for _, r := range s[i:] {
		return r
	}
	return 0
}
