package glossary

import (
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"unicode"

	"github.com/townsendmerino/aikit/ner"

	"github.com/masacento/honyaku/internal/docmodel"
)

// ExtractorConfig tunes extraction.
type ExtractorConfig struct {
	Labels    []string
	Threshold float64 // GLiNER2 sigmoid threshold (0 → model default 0.5)
	MinCount  int     // keep entries seen at least this many times
	Window    int     // text window size in words (0 → 1024)
}

// Extractor runs GLiNER2 over the book's translatable blocks and builds a
// frequency-counted candidate glossary.
type Extractor struct {
	m   *ner.GLiNER2
	cfg ExtractorConfig
}

// NewExtractor loads a GLiNER2 checkpoint from modelDir.
func NewExtractor(modelDir string, cfg ExtractorConfig) (*Extractor, error) {
	if len(cfg.Labels) == 0 {
		cfg.Labels = DefaultLabels
	}
	if cfg.MinCount <= 0 {
		cfg.MinCount = 2
	}
	if cfg.Window <= 0 {
		cfg.Window = 1024
	}
	if cfg.Threshold <= 0 {
		cfg.Threshold = 0.5
	}
	m, err := ner.LoadGLiNER2(modelDir)
	if err != nil {
		return nil, fmt.Errorf("GLiNER2 モデルを %s から読めない: %w", modelDir, err)
	}
	return &Extractor{m: m, cfg: cfg}, nil
}

// Extract walks all translatable block texts and returns the candidate
// glossary (surfaces + counts, no Ja yet).
func (e *Extractor) Extract(doc *docmodel.Document) (*Glossary, error) {
	g := NewGlossary()
	opts := ner.Opts{Threshold: e.cfg.Threshold, Nested: true}
	for _, f := range doc.Files {
		for _, b := range f.Blocks {
			if !b.Translatable {
				continue
			}
			text := strings.Join(strings.Fields(b.Text), " ")
			if text == "" {
				continue
			}
			for _, w := range windows(text, e.cfg.Window) {
				ents, err := e.m.Predict(w, e.cfg.Labels, opts)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", b.ID, err)
				}
				for _, ent := range ents {
					if !capitalized(ent.Text) {
						continue // English proper-noun evidence: names are capitalized
					}
					g.Put(Term{Surface: ent.Text, Kind: ent.Label, Count: 1})
				}
			}
		}
		slog.Info(fmt.Sprintf("  抽出済み: %s (候補 %d)", f.Path, len(g.Terms)))
	}
	// drop rare noise below MinCount
	for n, t := range g.Terms {
		if t.Count < e.cfg.MinCount {
			delete(g.Terms, n)
		}
	}
	return g, nil
}

// windows splits text into word windows of at most n words.
func windows(text string, n int) []string {
	words := strings.Fields(text)
	if len(words) <= n {
		return []string{text}
	}
	var out []string
	for i := 0; i < len(words); i += n {
		end := i + n
		if end > len(words) {
			end = len(words)
		}
		out = append(out, strings.Join(words[i:end], " "))
	}
	return out
}

var jsonExtract = regexp.MustCompile(`(?s)\{.*\}`)

// capitalized reports whether the surface starts with an uppercase letter —
// in English prose, mid-sentence capitalization is the proper-noun signal.
// Filters out common words the model mislabels as names (she, home, couch).
func capitalized(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r)
	}
	return false
}
