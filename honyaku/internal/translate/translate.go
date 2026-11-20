// Package translate translates chunks via an OpenAI-compatible API (e.g. Kimi).
package translate

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/masacento/honyaku/internal/chunker"
	"github.com/masacento/honyaku/internal/glossary"
	"github.com/masacento/honyaku/internal/usage"
)

// DefaultConcurrency is used when HONYAKU_CONCURRENCY is unset.
const DefaultConcurrency = 4

// Config holds the API connection settings. Built from environment variables
// (FromEnv); a profile may override fields afterwards.
type Config struct {
	BaseURL     string // e.g. https://api.moonshot.ai/v1
	APIKey      string
	Model       string
	Concurrency int
	SystemPrompt     string   // full system prompt ("" → System1 + System2)
	Temperature      *float64 // nil → API default
	MaxOutputTokens  int      // 0 → API default
}

// FromEnv builds the configuration from environment variables:
// HONYAKU_BASE_URL (default: Moonshot), OPENAI_API_KEY | HONYAKU_API_KEY,
// HONYAKU_MODEL (default: kimi-k2-0905-preview), HONYAKU_CONCURRENCY.
func FromEnv() (Config, error) {
	cfg := Config{
		BaseURL:     envOr("HONYAKU_BASE_URL", "https://api.kimi.com/coding/v1"),
		Model:       envOr("HONYAKU_MODEL", "kimi-for-coding"),
		Concurrency: DefaultConcurrency,
	}
	cfg.APIKey = os.Getenv("HONYAKU_API_KEY")
	if cfg.APIKey == "" {
		cfg.APIKey = os.Getenv("OPENAI_API_KEY")
	}
	if cfg.APIKey == "" {
		return cfg, fmt.Errorf("HONYAKU_API_KEY (または OPENAI_API_KEY) が無い")
	}
	if v := os.Getenv("HONYAKU_CONCURRENCY"); v != "" {
		n := 0
		for _, r := range v {
			if r < '0' || r > '9' {
				n = -1
				break
			}
			n = n*10 + int(r-'0')
		}
		if n > 0 {
			cfg.Concurrency = n
		}
	}
	return cfg, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Client translates chunks through an LLM implementation.
type Client struct {
	llm       LLM
	system    string   // system prompt for chunk translation
	temperature *float64
	maxTokens int
}

// NewClient creates a client backed by the OpenAI-compatible HTTP endpoint.
func NewClient(cfg Config) *Client {
	sys := cfg.SystemPrompt
	if sys == "" {
		sys = System1 + "\n\n" + System2
	}
	return &Client{llm: NewHTTPLLM(cfg), system: sys, temperature: cfg.Temperature, maxTokens: cfg.MaxOutputTokens}
}

// NewClientForLLM creates a client with an injected LLM (tests / fakes).
func NewClientForLLM(llm LLM) *Client {
	return &Client{llm: llm, system: System1 + "\n\n" + System2}
}

// System1 defines the translation style rules (kept fixed so prefix-match caching works).
const System1 = `あなたは商用書籍の英日翻訳者である。以下のスタイル規定に従う。
- 常体 (だ・である) を基本とし、本文は自然で読みやすい日本語にする
- 句読点は「、。」、引用には鉤括弧「」を使う
- 算用数字・単位・固有名詞の表記は原文に従う
- 箇条書き・見出しは簡潔に、体言止めや名詞句を許容する
- 原文の意味を欠落させず、意訳のしすぎを避ける`

// System2 contains book-specific policies.
const System2 = `この書籍は技術・ビジネス系のノンフィクションである。
- 技術用語は業界で定着したカタカナ語・漢字語を使う
- 訳語はチャンク全体で一貫させる`

// blockResult is one block of the structured output. The ID is the block's
// index within the chunk (number or numeric string, as models vary).
type blockResult struct {
	ID any    `json:"id"`
	Ja string `json:"ja"`
}

// Result is a single chunk translation (block ordinal → translated text).
type Result struct {
	ChunkID string
	File    string
	Ja      map[int]string // block ordinal → translated text
	Usage   usage.Usage    // token consumption of the successful call
	Wasted  usage.Usage    // tokens spent on failed/lint-rejected attempts
}

// TranslateChunk translates a chunk. It returns an error if IDs are missing
// or token pairs are broken (the caller retries). terms is the chunk's
// glossary subset (may be nil); it is injected so renderings stay consistent.
func (c *Client) TranslateChunk(ctx context.Context, ch chunker.Chunk, terms []*glossary.Term) (*Result, error) {
	res, _, err := c.TranslateChunkFeedback(ctx, ch, terms, "")
	return res, err
}

// TranslateChunkFeedback is TranslateChunk with lint findings from a previous
// attempt appended to the instruction (the fix loop).
func (c *Client) TranslateChunkFeedback(ctx context.Context, ch chunker.Chunk, terms []*glossary.Term, feedback string) (*Result, usage.Usage, error) {
	user := buildUserPrompt(ch, terms)
	instruction := `以上の各ブロックを日本語に翻訳せよ。
出力は次の JSON 形式のみ (説明文は書かない):
{"blocks":[{"id":<ブロック番号(整数)>,"ja":"<訳文>"}]}
- 入力に出現した全てのブロック番号 [0] [1] [2]... を 1 回ずつ、整数の id として含めること
- 原文中の ⟦0⟧…⟦/0⟧ 形式のトークン対は、対応関係と番号を変えずに訳文中の正しい位置へ置くこと
- トークン内のテキストは訳文に置き換えてよいが、⟦ と ⟧ のマーカー自体は壊さないこと
- 翻訳しない引用記号や URL はそのまま維持する
- 原文の [Illustration: ...] は挿絵の位置を示すプレースホルダである。角括弧を保って「[図 …]」のように訳し、【】や「挿図」の語は使わないこと`
	if feedback != "" {
		instruction += "\n\n## 前回の訳文に対する検査結果 (全て解消すること)\n" + feedback
	}
	req := CompletionRequest{System: c.system, User: user + "\n\n" + instruction, Temperature: c.temperature, MaxOutputTokens: c.maxTokens}
	raw, u, err := c.llm.Complete(ctx, req)
	if err != nil {
		return nil, u, err
	}
	res, err := parseResult(ch, raw)
	if err != nil {
		return nil, u, err
	}
	res.Usage = u
	return res, usage.Usage{}, nil
}

var jsonExtractRx = regexp.MustCompile(`(?s)\{.*\}`)

func parseResult(ch chunker.Chunk, raw string) (*Result, error) {
	m := jsonExtractRx.FindString(raw)
	if m == "" {
		return nil, fmt.Errorf("JSON が応答に含まれない: %.300s", raw)
	}
	var out struct {
		Blocks []blockResult `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(m), &out); err != nil {
		return nil, fmt.Errorf("構造化出力を解釈できない: %w: %.300s", err, raw)
	}
	res := &Result{ChunkID: ch.ID, File: ch.File, Ja: map[int]string{}}
	seen := map[int]bool{}
	for _, b := range out.Blocks {
		n, ok := blockIndex(b.ID)
		if !ok || n < 0 || n >= len(ch.Blocks) {
			return nil, fmt.Errorf("不正なブロック番号 %v: %.300s", b.ID, raw)
		}
		if seen[n] {
			return nil, fmt.Errorf("ブロック番号 %d が重複している", n)
		}
		seen[n] = true
		res.Ja[ch.Blocks[n].Ordinal] = b.Ja
	}
	var missing []int
	for i := range ch.Blocks {
		if !seen[i] {
			missing = append(missing, i)
		}
	}
	if len(missing) > 0 {
		strs := make([]string, len(missing))
		for i, n := range missing {
			strs[i] = strconv.Itoa(n)
		}
		return nil, fmt.Errorf("ブロック番号が欠落: %s: 応答 %.300s", strings.Join(strs, ","), raw)
	}
	return res, nil
}

// blockIndex converts the returned ID (number or numeric string) to an index.
func blockIndex(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	}
	return 0, false
}

func buildUserPrompt(ch chunker.Chunk, terms []*glossary.Term) string {
	var sb strings.Builder
	if len(ch.Headings) > 0 {
		sb.WriteString("## 見出し階層\n")
		for _, h := range ch.Headings {
			sb.WriteString("> " + h + "\n")
		}
		sb.WriteString("\n")
	}
	if len(ch.Context) > 0 {
		sb.WriteString("## 前文 (参照のみ・翻訳しない)\n")
		for _, c := range ch.Context {
			sb.WriteString("> " + c + "\n")
		}
		sb.WriteString("\n")
	}
	if len(terms) > 0 {
		sb.WriteString("## 用語表 (この訳語で統一すること)\n")
		for _, t := range terms {
			name := t.Surface
			if t.Display != "" {
				name = t.Display
			}
			switch {
			case t.KeepOriginal:
				fmt.Fprintf(&sb, "- %s → 原綴りのまま (%s)\n", name, t.Kind)
			case t.Ja != "":
				fmt.Fprintf(&sb, "- %s → %s (%s)\n", name, t.Ja, t.Kind)
			}
		}
		sb.WriteString("\n")
	}
	sb.WriteString("## 翻訳対象\n")
	for i, b := range ch.Blocks {
		fmt.Fprintf(&sb, "[%d] (%s)\n%s\n\n", i, b.Kind, b.Text)
	}
	return sb.String()
}
