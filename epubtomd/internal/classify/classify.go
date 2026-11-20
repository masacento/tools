package classify

import (
	"context"
	"fmt"
	"strings"
)

type Options struct {
	MergeHead int
	MinChars  int
	Model     string
	APIKey    string
}

func Classify(ctx context.Context, chapters []RawChapter, opt Options) ([]Decision, error) {
	if opt.APIKey == "" {
		return nil, fmt.Errorf("API key is required")
	}

	stubs := make([]ChapterStub, 0, len(chapters))
	for _, rc := range chapters {
		head := rc.Markdown
		if len(head) > opt.MergeHead {
			head = head[:opt.MergeHead]
		}
		head = strings.TrimSpace(head)
		stubs = append(stubs, ChapterStub{
			Index: rc.Index,
			Title: rc.Title,
			Head:  head,
		})
	}

	llmDecisions, err := WithLLM(ctx, opt.APIKey, opt.Model, stubs)
	if err != nil {
		return nil, fmt.Errorf("llm classification failed: %w", err)
	}

	decisions := make([]Decision, len(chapters))
	for i, rc := range chapters {
		decisions[i] = Decision{
			Index: i,
			Kind:  KindChapter,
			Title: rc.Title,
			Why:   "default",
		}
	}

	for _, d := range llmDecisions {
		if d.Index >= 0 && d.Index < len(decisions) {
			decisions[d.Index] = d
			decisions[d.Index].Why = "llm"
		}
	}

	minChars := opt.MinChars
	if minChars <= 0 {
		minChars = 200
	}
	for i, d := range decisions {
		if d.Kind == KindSkip {
			continue
		}
		if len(strings.TrimSpace(chapters[i].Markdown)) < minChars {
			decisions[i].Kind = KindSkip
			decisions[i].Why = "short"
		}
	}

	return decisions, nil
}
