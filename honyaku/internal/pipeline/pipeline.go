// Package pipeline serializes the stages (chunk → translate → writeback),
// supports resuming, and shows progress. Translation results are kept in
// work/chunks/; on re-run, only untranslated chunks are processed.
package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/masacento/honyaku/internal/chunker"
	"github.com/masacento/honyaku/internal/docmodel"
	"github.com/masacento/honyaku/internal/glossary"
	"github.com/masacento/honyaku/internal/lint"
	"github.com/masacento/honyaku/internal/profile"
	"github.com/masacento/honyaku/internal/translate"
	"github.com/masacento/honyaku/internal/usage"
)

// Options are the run options.
type Options struct {
	Work        string
	Only        string // substring filter on file names (e.g. ch03)
	Concurrency int
	Retries     int
	Target      int
	Max         int
	Profile     *profile.Profile // optional translation profile (overrides defaults)
	LLM         translate.LLM    // injectable LLM (tests); nil uses the HTTP endpoint
}

// effectiveTarget returns the chunker target size from options, falling back
// to the profile, then the built-in default.
func (o Options) effectiveTarget() int {
	if o.Target > 0 {
		return o.Target
	}
	if o.Profile != nil && o.Profile.Chunk.TargetChars > 0 {
		return o.Profile.Chunk.TargetChars
	}
	return 0
}

func (o Options) effectiveMax() int {
	if o.Max > 0 {
		return o.Max
	}
	if o.Profile != nil && o.Profile.Chunk.MaxChars > 0 {
		return o.Profile.Chunk.MaxChars
	}
	return 0
}

func (o Options) effectiveRetries() int {
	if o.Retries > 0 {
		return o.Retries
	}
	if o.Profile != nil && o.Profile.Retry.MaxAttempts > 0 {
		return o.Profile.Retry.MaxAttempts
	}
	return 1
}

// disabledRules parses the profile's lint.disabled_rules once (nil → none).
func (o Options) disabledRules() (map[lint.Rule]bool, error) {
	if o.Profile == nil || len(o.Profile.Lint.DisabledRules) == 0 {
		return nil, nil
	}
	return lint.RuleSet(o.Profile.Lint.DisabledRules)
}

// Run performs chunk → translate → writeback to ja/.
func Run(ctx context.Context, cfg translate.Config, opts Options) error {
	if opts.Concurrency <= 0 {
		opts.Concurrency = cfg.Concurrency
	}
	opts.Retries = opts.effectiveRetries()
	disabled, err := opts.disabledRules()
	if err != nil {
		return err
	}
	doc, err := docmodel.Load(filepath.Join(opts.Work, "doc.json"))
	if err != nil {
		return err
	}
	chunks := chunker.Build(doc, opts.effectiveTarget(), opts.effectiveMax())
	if opts.Only != "" {
		chunks = filter(chunks, opts.Only)
	}
	gl, err := loadGlossary(opts.Work, opts.Profile)
	if err != nil {
		return err
	}
	chunksDir := filepath.Join(opts.Work, "chunks")
	if err := os.MkdirAll(chunksDir, 0o750); err != nil {
		return err
	}

	var pending []chunker.Chunk
	for _, ch := range chunks {
		if _, err := os.Stat(chunkPath(chunksDir, ch.ID)); err == nil {
			continue
		}
		pending = append(pending, ch)
	}
	slog.Info(fmt.Sprintf("チャンク %d 件 (未翻訳 %d 件, 並列 %d)", len(chunks), len(pending), opts.Concurrency))

	var client *translate.Client
	if opts.LLM != nil {
		client = translate.NewClientForLLM(opts.LLM)
	} else {
		client = translate.NewClient(cfg)
	}
	// Workers share a cancelable context: a permanent API error (401/403)
	// cancels it and aborts the whole run instead of burning the queue.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	jobs := make(chan chunker.Chunk)
	errs := make(chan error, len(pending))
	var wg sync.WaitGroup
	for range opts.Concurrency {
		wg.Go(func() {
			for ch := range jobs {
				if ctx.Err() != nil {
					return // a permanent error aborted the run; stop draining
				}
				var terms []*glossary.Term
				if gl != nil {
					terms = glossary.Match(chunkText(ch), gl)
				}
				if err := translateWithRetry(ctx, cancel, client, ch, terms, chunkPath(chunksDir, ch.ID), opts.Retries, disabled); err != nil {
					errs <- fmt.Errorf("%s: %w", ch.ID, err)
				}
			}
		})
	}
	done := 0
	for _, ch := range pending {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			close(errs)
			if err := firstErr(errs); err != nil {
				return err // the root cause (e.g. 403), not the cancellation
			}
			return ctx.Err()
		case jobs <- ch:
		}
		done++
		if done%10 == 0 {
			slog.Info(fmt.Sprintf("  進捗 %d/%d", done, len(pending)))
		}
	}
	close(jobs)
	wg.Wait()
	close(errs)
	if err := firstErr(errs); err != nil {
		return err
	}

	if err := writeback(opts.Work, chunksDir, chunks); err != nil {
		return err
	}
	if err := FinalizeReport(opts.Work, chunks, chunksDir, disabled); err != nil {
		return err
	}
	slog.Info("work/ja/ へ書き戻しました。pack で epub を再構築できます。")
	return nil
}

// FinalizeReport re-runs the per-chunk lint over the persisted translations
// plus the global glossary-consistency pass, aggregates token usage, and
// writes work/report.md and work/usage.json. disabled (may be nil) suppresses
// findings by rule.
func FinalizeReport(work string, chunks []chunker.Chunk, chunksDir string, disabled map[lint.Rule]bool) error {
	results, usages, err := loadResults(chunksDir, chunks)
	if err != nil {
		return err
	}
	gl, err := loadGlossary(work, nil)
	if err != nil {
		return err
	}
	global := lint.FilterFindings(lint.GlossaryConsistency(chunks, results, gl), disabled)
	byChunk := map[string][]lint.Finding{}
	for _, f := range global {
		byChunk[f.ChunkID] = append(byChunk[f.ChunkID], f)
	}
	reports := make([]lint.ChunkReport, 0, len(chunks))
	blocks := 0
	for _, ch := range chunks {
		blocks += len(ch.Blocks)
		res := results[ch.ID]
		if res == nil {
			continue // untranslated chunk: leave it out of the report
		}
		var terms []*glossary.Term
		if gl != nil {
			terms = glossary.Match(chunkText(ch), gl)
		}
		fs := lint.FilterFindings(lint.LintChunk(ch, res, terms), disabled)
		fs = append(fs, byChunk[ch.ID]...)
		reports = append(reports, lint.ChunkReport{ID: ch.ID, File: ch.File, Findings: fs, NeedsReview: len(fs) > 0})
	}
	// Aggregate token usage from the persisted chunk files: safe to re-run
	// after an interruption because every completed chunk carries its usage.
	var total, wasted usage.Usage
	for _, ch := range chunks {
		total.Add(usages[ch.ID])
		wasted.Add(usages[ch.ID+".wasted"])
	}
	path := filepath.Join(work, "report.md")
	if err := lint.WriteReport(path, len(chunks), blocks, reports, total, wasted); err != nil {
		return err
	}
	usagePath := filepath.Join(work, "usage.json")
	ub, err := json.MarshalIndent(map[string]usage.Usage{"total": total, "wasted": wasted}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(usagePath, append(ub, '\n'), 0o600); err != nil {
		return err
	}
	review := 0
	for _, r := range reports {
		if r.NeedsReview {
			review++
		}
	}
	slog.Info(fmt.Sprintf("レポート: %s (要確認 %d / %d チャンク)", path, review, len(chunks)))
	slog.Info(fmt.Sprintf("トークン: 入力 %d / 出力 %d (%d コール, 失敗・再試行分 %d) → %s",
		total.PromptTokens, total.CompletionTokens, total.Calls, wasted.Total(), usagePath))
	return nil
}

// loadResults loads all persisted chunk results plus their usage records.
func loadResults(chunksDir string, chunks []chunker.Chunk) (map[string]*translate.Result, map[string]usage.Usage, error) {
	results := map[string]*translate.Result{}
	usages := map[string]usage.Usage{}
	for _, ch := range chunks {
		b, err := os.ReadFile(chunkPath(chunksDir, ch.ID))
		if err != nil {
			continue // untranslated chunk: leave it out of the report
		}
		var cf chunkFile
		if err := json.Unmarshal(b, &cf); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", ch.ID, err)
		}
		results[ch.ID] = &translate.Result{ChunkID: ch.ID, File: ch.File, Ja: cf.Ja}
		usages[ch.ID] = cf.Usage
		usages[ch.ID+".wasted"] = cf.Wasted
	}
	return results, usages, nil
}

// firstErr returns the first error from a closed channel, if any.
func firstErr(errs <-chan error) error {
	for err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func translateWithRetry(
	ctx context.Context, cancel context.CancelFunc, client *translate.Client, ch chunker.Chunk, terms []*glossary.Term, path string, retries int,
	disabled map[lint.Rule]bool,
) error {
	var lastErr error
	var best *translate.Result
	var bestFindings []lint.Finding
	var wasted usage.Usage
	feedback := ""
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			slog.Info(fmt.Sprintf("  リトライ %s (%d/%d): %v", ch.ID, attempt, retries, lastErr))
		}
		res, u, err := client.TranslateChunkFeedback(ctx, ch, terms, feedback)
		wasted.Add(u) // every call costs tokens; failures and rejects are tracked
		if err != nil {
			var pe *translate.PermanentError
			if errors.As(err, &pe) {
				// 401/403 etc.: retrying other chunks is pointless — abort.
				cancel()
				return err
			}
			lastErr = err
			if ctx.Err() != nil {
				return ctx.Err()
			}
			continue
		}
		findings := lint.FilterFindings(lint.LintChunk(ch, res, terms), disabled)
		if len(findings) == 0 {
			res.Wasted = wasted
			return saveResult(path, res, nil)
		}
		if best == nil || len(findings) < len(bestFindings) {
			best, bestFindings = res, findings
		}
		lastErr = fmt.Errorf("lint %d 件: %s", len(findings), findings[0])
		feedback = lint.Feedback(findings)
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if best != nil {
		// Improvement stalled: keep the best attempt and flag it for review
		// instead of dropping the chunk.
		slog.Warn(fmt.Sprintf("  %s: lint %d 件が残ったまま needs_review とする", ch.ID, len(bestFindings)))
		best.Wasted = wasted
		return saveResult(path, best, bestFindings)
	}
	return fmt.Errorf("リトライ %d 回で失敗 (消費トークン %d): %w", retries, wasted.Total(), lastErr)
}

type chunkFile struct {
	ChunkID     string         `json:"chunk_id"`
	File        string         `json:"file"`
	Ja          map[int]string `json:"ja"` // ordinal → translated text
	NeedsReview bool           `json:"needs_review,omitempty"`
	Findings    []lint.Finding `json:"findings,omitempty"`
	Usage       usage.Usage    `json:"usage"`            // tokens of the saved attempt
	Wasted      usage.Usage    `json:"wasted,omitempty"` // tokens of failed/rejected attempts
}

func chunkPath(dir, id string) string {
	return filepath.Join(dir, strings.NewReplacer("/", "_", "#", "_").Replace(id)+".json")
}

func saveResult(path string, res *translate.Result, findings []lint.Finding) error {
	b, err := json.MarshalIndent(chunkFile{
		ChunkID: res.ChunkID, File: res.File, Ja: res.Ja,
		NeedsReview: len(findings) > 0, Findings: findings,
		Usage: res.Usage, Wasted: res.Wasted,
	}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

// writeback applies the translation results to the DOM and writes them to work/ja/.
// The source file is taken from the freshly built chunks, never from the
// persisted JSON (older result files may have an empty or stale file field).
func writeback(work string, chunksDir string, chunks []chunker.Chunk) error {
	fileOf := make(map[string]string, len(chunks))
	for _, ch := range chunks {
		fileOf[ch.ID] = ch.File
	}
	perFile, err := collectResults(chunksDir, fileOf)
	if err != nil {
		return err
	}
	if err := applyPerFile(work, perFile); err != nil {
		return err
	}
	return nil
}

// collectResults loads the persisted chunk results grouped by source file.
func collectResults(chunksDir string, fileOf map[string]string) (map[string]map[int]string, error) {
	entries, err := os.ReadDir(chunksDir)
	if err != nil {
		return nil, err
	}
	perFile := map[string]map[int]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(chunksDir, e.Name()))
		if err != nil {
			return nil, err
		}
		var cf chunkFile
		if err := json.Unmarshal(b, &cf); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		file := cf.File
		if file == "" {
			file = fileOf[cf.ChunkID]
		}
		if file == "" {
			return nil, fmt.Errorf("%s: ソースファイルが特定できない (chunk_id=%s)", e.Name(), cf.ChunkID)
		}
		m := perFile[file]
		if m == nil {
			m = map[int]string{}
			perFile[file] = m
		}
		maps.Copy(m, cf.Ja)
	}
	return perFile, nil
}

// applyPerFile writes the translated DOM for each source file to work/ja/.
func applyPerFile(work string, perFile map[string]map[int]string) error {
	jaDir := filepath.Join(work, "ja")
	if err := os.MkdirAll(jaDir, 0o750); err != nil {
		return err
	}
	files := slices.Sorted(maps.Keys(perFile))
	for _, f := range files {
		rel, err := safeRel(f)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(work, "src", rel))
		if err != nil {
			return err
		}
		out, warnings, err := docmodel.ApplyToFile(raw, perFile[f])
		if err != nil {
			return fmt.Errorf("%s: %w", f, err)
		}
		for _, w := range warnings {
			slog.Warn(fmt.Sprintf("  書き戻し %s: %s", f, w))
		}
		dst := filepath.Join(jaDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return err
		}
		// rel is validated by safeRel (no absolute path, no ".."), so the
		// joined path cannot escape jaDir.
		if err := os.WriteFile(dst, out, 0o600); err != nil { //nolint:gosec // G703: rel is validated above
			return err
		}
		slog.Info(fmt.Sprintf("  書き戻し: %s (%d ブロック)", f, len(perFile[f])))
	}
	return nil
}

// safeRel validates that a path from persisted JSON stays inside the work
// tree (no absolute paths, no ".." components) to prevent path traversal.
func safeRel(f string) (string, error) {
	rel := filepath.FromSlash(f)
	if filepath.IsAbs(rel) || strings.HasPrefix(filepath.ToSlash(filepath.Clean(rel)), "../") {
		return "", fmt.Errorf("不正なパス: %s", f)
	}
	return rel, nil
}

// chunkText concatenates the chunk's block texts (tokens stripped) for
// glossary matching.
func chunkText(ch chunker.Chunk) string {
	var sb strings.Builder
	for _, b := range ch.Blocks {
		sb.WriteString(b.Text)
		sb.WriteString("\n")
	}
	return sb.String()
}

func filter(chunks []chunker.Chunk, only string) []chunker.Chunk {
	var out []chunker.Chunk
	for _, ch := range chunks {
		if strings.Contains(ch.File, only) {
			out = append(out, ch)
		}
	}
	return out
}
