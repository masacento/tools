// glossary.go — the glossary stage: extract candidates with GLiNER2, then
// with -llm decide Japanese renderings with the LLM. Persisted to
// work/glossary.yml. Re-running merges into the existing file so hand edits
// survive.
package pipeline

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/masacento/honyaku/internal/docmodel"
	"github.com/masacento/honyaku/internal/glossary"
	"github.com/masacento/honyaku/internal/profile"
	"github.com/masacento/honyaku/internal/translate"
	"github.com/masacento/honyaku/internal/usage"
)

// GlossaryOptions are the glossary stage options.
type GlossaryOptions struct {
	Work      string
	ModelDir  string // GLiNER2 checkpoint directory
	MinCount  int
	Threshold float64       // GLiNER2 confidence threshold (0 → 0.5)
	UseLLM    bool          // run the LLM translation step (false = extraction only)
	LLM       translate.LLM // injectable LLM (tests); nil uses the HTTP endpoint
}

// completer adapts translate.LLM to glossary.Completer.
type completer struct{ llm translate.LLM }

func (c completer) Complete(ctx context.Context, req glossary.Prompt) (string, usage.Usage, error) {
	return c.llm.Complete(ctx, translate.CompletionRequest{System: req.System, User: req.User})
}

// Glossary runs the glossary stage and writes work/glossary.yml.
func Glossary(ctx context.Context, cfg translate.Config, opts GlossaryOptions) error {
	doc, err := docmodel.Load(filepath.Join(opts.Work, "doc.json"))
	if err != nil {
		return err
	}
	ex, err := glossary.NewExtractor(opts.ModelDir, glossary.ExtractorConfig{
		MinCount:  opts.MinCount,
		Threshold: opts.Threshold,
	})
	if err != nil {
		return err
	}
	fresh, err := ex.Extract(doc)
	if err != nil {
		return err
	}
	slog.Info(fmt.Sprintf("GLiNER2 候補 %d 件", len(fresh.Terms)))

	g := fresh
	path := filepath.Join(opts.Work, "glossary.yml")
	if _, err := os.Stat(path); err == nil {
		prev, err := glossary.LoadGlossary(path)
		if err != nil {
			return err
		}
		g = prev
		g.Merge(fresh)
		slog.Info(fmt.Sprintf("既存の glossary.yml を引き継ぎ (確定済みは上書きしません)"))
	}

	if !opts.UseLLM {
		if err := g.Save(path); err != nil {
			return err
		}
		slog.Info(fmt.Sprintf("%s を書き出しました (候補 %d 件、訳語未決定)。-llm で LLM に訳語を決めさせます。", path, len(g.Terms)))
		return nil
	}
	var llm translate.LLM
	if opts.LLM != nil {
		llm = opts.LLM
	} else {
		llm = translate.NewHTTPLLM(cfg)
	}
	slog.Info(fmt.Sprintf("訳語を LLM (%s) に問い合わせ中...", cfg.Model))
	du, err := glossary.Decide(ctx, completer{llm}, g)
	slog.Info(fmt.Sprintf("訳語決定トークン: 入力 %d / 出力 %d", du.PromptTokens, du.CompletionTokens))
	if err != nil {
		return fmt.Errorf("訳語の決定に失敗: %w", err)
	}
	decided := 0
	for _, t := range g.Terms {
		if t.Ja != "" || t.KeepOriginal {
			decided++
		}
	}
	if err := g.Save(path); err != nil {
		return err
	}
	slog.Info(fmt.Sprintf("%s を書き出しました (確定 %d / %d)。手で修正してから run してください。", path, decided, len(g.Terms)))
	return nil
}

// loadGlossary reads work/glossary.yml (or the profile's glossary.path) if
// present; a missing file is not an error (translation then runs without term
// injection). Profile static terms are folded in and win over the file.
func loadGlossary(work string, prof *profile.Profile) (*glossary.Glossary, error) {
	path := filepath.Join(work, "glossary.yml")
	if prof != nil && prof.Glossary.Path != "" {
		path = prof.Glossary.Path
	}
	var g *glossary.Glossary
	if _, err := os.Stat(path); err == nil {
		var err error
		g, err = glossary.LoadGlossary(path)
		if err != nil {
			return nil, err
		}
		slog.Info(fmt.Sprintf("glossary を読み込みました (%d 語): %s", len(g.Terms), path))
	}
	if prof != nil && len(prof.Glossary.Static) > 0 {
		if g == nil {
			g = glossary.NewGlossary()
		}
		for _, t := range prof.Glossary.Static {
			g.Put(t)
		}
		slog.Info(fmt.Sprintf("プロファイルの静的用語を適用 (%d 語)", len(prof.Glossary.Static)))
	}
	return g, nil
}
