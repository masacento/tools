package lint

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/masacento/honyaku/internal/usage"
)

// ChunkReport is the lint outcome for one chunk (fix-loop findings plus any
// global-pass findings).
type ChunkReport struct {
	ID          string
	File        string
	Findings    []Finding
	NeedsReview bool
}

// WriteReport renders the human-readable needs_review report as markdown and
// writes it to path.
func WriteReport(path string, totalChunks, totalBlocks int, reports []ChunkReport, total, wasted usage.Usage) error {
	var review []ChunkReport
	counts := map[Rule]int{}
	for _, r := range reports {
		if r.NeedsReview {
			review = append(review, r)
		}
		for _, f := range r.Findings {
			counts[f.Rule]++
		}
	}
	rules := make([]Rule, 0, len(counts))
	for r := range counts {
		rules = append(rules, r)
	}
	sort.Slice(rules, func(i, j int) bool { return counts[rules[i]] > counts[rules[j]] })

	var sb strings.Builder
	fmt.Fprintf(&sb, "# 翻訳検査レポート\n\n")
	fmt.Fprintf(&sb, "- チャンク: %d 件 / ブロック: %d 件\n", totalChunks, totalBlocks)
	fmt.Fprintf(&sb, "- 要確認 (needs_review): %d チャンク\n", len(review))
	findingTotal := 0
	for _, c := range counts {
		findingTotal += c
	}
	fmt.Fprintf(&sb, "- Finding 総数: %d 件\n\n", findingTotal)

	sb.WriteString("| ルール | 件数 |\n|---|---|\n")
	for _, r := range rules {
		fmt.Fprintf(&sb, "| `%s` | %d |\n", r, counts[r])
	}
	if len(rules) == 0 {
		sb.WriteString("| (問題なし) | 0 |\n")
	}
	sb.WriteString("\n")

	fmt.Fprintf(&sb, "## トークン消費\n\n")
	fmt.Fprintf(&sb, "- 呼び出し: %d 回\n", total.Calls)
	fmt.Fprintf(&sb, "- 入力: %d トークン\n", total.PromptTokens)
	fmt.Fprintf(&sb, "- 出力: %d トークン\n", total.CompletionTokens)
	if w := wasted.Total(); w > 0 {
		fmt.Fprintf(&sb, "- 失敗・再試行分: %d トークン\n", w)
	}
	sb.WriteString("\n")

	if len(review) == 0 {
		sb.WriteString("すべてのチャンクが検査を通過しました。\n")
	} else {
		sb.WriteString("## 要確認チャンク\n\n")
		sort.Slice(review, func(i, j int) bool { return review[i].ID < review[j].ID })
		for _, r := range review {
			fmt.Fprintf(&sb, "### %s (%s)\n\n", r.ID, r.File)
			for _, f := range r.Findings {
				fmt.Fprintf(&sb, "- `%s` %s: %s\n", f.Rule, f.BlockID, f.Detail)
			}
			sb.WriteString("\n")
		}
	}
	return os.WriteFile(path, []byte(sb.String()), 0o600)
}
