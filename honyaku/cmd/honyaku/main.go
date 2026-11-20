// Command honyaku is a CLI that translates EPUB files from English to Japanese.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/masacento/honyaku/internal/chunker"
	"github.com/masacento/honyaku/internal/docmodel"
	"github.com/masacento/honyaku/internal/epub"
	"github.com/masacento/honyaku/internal/pipeline"
	"github.com/masacento/honyaku/internal/profile"
	"github.com/masacento/honyaku/internal/translate"
	"github.com/masacento/honyaku/internal/workspace"
)

func cmdCtx() context.Context {
	return context.Background()
}

// previewLen truncates block text in the "blocks" listing.
const previewLen = 60

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "エラー:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `使い方:
  honyaku translate book.epub -o out.epub   unpack → 翻訳 → pack を一括実行
  honyaku unpack book.epub -o work/         epub を分解して work/ へ
  honyaku glossary work/ [-model dir] [-llm]  用語表 work/glossary.yml を作る (-llm で訳語も決定)
  honyaku run work/ [--only ch03]           チャンク翻訳と ja/ への書き戻し
  honyaku lint     work/               # 訳了分に翻訳固有 lint をかけ work/report.md を更新
  honyaku pack work/ -o out.epub            work/ から epub を再構築
  honyaku blocks work/                      ブロック一覧を表示

プロファイル (-profile ファイル.yml, 省略時は環境変数 HONYAKU_PROFILE) で
プロンプト・スタイル・用語・チャンク・出力 (縦書きなど) を指定できます。`)
}

// loadProfileOpt loads the profile given by -profile (falling back to
// HONYAKU_PROFILE). No flag and no env var → nil, nil.
func loadProfileOpt(path string) (*profile.Profile, error) {
	if path == "" {
		path = os.Getenv("HONYAKU_PROFILE")
	}
	if path == "" {
		return nil, nil
	}
	p, err := profile.Load(path)
	if err != nil {
		return nil, err
	}
	slog.Info(fmt.Sprintf("プロファイル %s を読み込みました (%s)", path, p.Name))
	return p, nil
}

// profileConfig applies the profile's LLM settings and system prompt to cfg.
func profileConfig(cfg translate.Config, p *profile.Profile) translate.Config {
	if p == nil {
		return cfg
	}
	if p.LLM.BaseURL != "" {
		cfg.BaseURL = p.LLM.BaseURL
	}
	if p.LLM.Model != "" {
		cfg.Model = p.LLM.Model
	}
	cfg.Temperature = p.LLM.Temperature
	cfg.MaxOutputTokens = p.LLM.MaxOutputTokens
	cfg.SystemPrompt = p.SystemPrompt(translate.System1)
	return cfg
}

// profileSkipRx compiles the profile's input.skip_file_regex (nil → default).
func profileSkipRx(p *profile.Profile) (*regexp.Regexp, error) {
	if p == nil || p.Input.SkipFileRegex == "" {
		return nil, nil
	}
	return regexp.Compile(p.Input.SkipFileRegex)
}

func run(cmd string, args []string) error {
	switch cmd {
	case "translate":
		return runTranslate(args)
	case "unpack":
		fs := flag.NewFlagSet("unpack", flag.ExitOnError)
		out := fs.String("o", "work", "output directory")
		profilePath := fs.String("profile", "", "profile YAML (default: HONYAKU_PROFILE)")
		if err := parse(fs, args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("epub ファイルを 1 つ指定してください")
		}
		p, err := loadProfileOpt(*profilePath)
		if err != nil {
			return err
		}
		skipRx, err := profileSkipRx(p)
		if err != nil {
			return err
		}
		return cmdUnpack(fs.Arg(0), *out, skipRx)
	case "glossary":
		fs := flag.NewFlagSet("glossary", flag.ExitOnError)
		model := fs.String("model", os.Getenv("HONYAKU_NER_MODEL"), "GLiNER2 checkpoint directory")
		minCount := fs.Int("min-count", 2, "keep terms seen at least this many times")
		threshold := fs.Float64("threshold", 0.5, "GLiNER2 confidence threshold")
		llm := fs.Bool("llm", false, "also decide Japanese renderings with the LLM")
		profilePath := fs.String("profile", "", "profile YAML (default: HONYAKU_PROFILE)")
		if err := parse(fs, args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("work ディレクトリを指定してください")
		}
		if *model == "" {
			return fmt.Errorf("-model (または HONYAKU_NER_MODEL) で GLiNER2 チェックポイントを指定してください")
		}
		var cfg translate.Config
		if *llm {
			var err error
			cfg, err = translate.FromEnv()
			if err != nil {
				return err
			}
			p, err := loadProfileOpt(*profilePath)
			if err != nil {
				return err
			}
			cfg = profileConfig(cfg, p)
		}
		return pipeline.Glossary(cmdCtx(), cfg, pipeline.GlossaryOptions{
			Work:      fs.Arg(0),
			ModelDir:  *model,
			MinCount:  *minCount,
			Threshold: *threshold,
			UseLLM:    *llm,
		})
	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		only := fs.String("only", "", "substring match on target files (e.g. ch03)")
		workers := fs.Int("concurrency", 0, "number of workers (default: HONYAKU_CONCURRENCY)")
		profilePath := fs.String("profile", "", "profile YAML (default: HONYAKU_PROFILE)")
		if err := parse(fs, args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("work ディレクトリを指定してください")
		}
		p, err := loadProfileOpt(*profilePath)
		if err != nil {
			return err
		}
		cfg, err := translate.FromEnv()
		if err != nil {
			return err
		}
		cfg = profileConfig(cfg, p)
		if *workers > 0 {
			cfg.Concurrency = *workers
		}
		return pipeline.Run(cmdCtx(), cfg, pipeline.Options{
			Work:        fs.Arg(0),
			Only:        *only,
			Concurrency: cfg.Concurrency,
			Profile:     p,
		})
	case "lint":
		fs := flag.NewFlagSet("lint", flag.ExitOnError)
		if err := parse(fs, args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("work ディレクトリを指定してください")
		}
		return cmdLint(fs.Arg(0))
	case "pack":
		fs := flag.NewFlagSet("pack", flag.ExitOnError)
		out := fs.String("o", "out.epub", "output epub")
		profilePath := fs.String("profile", "", "profile YAML (default: HONYAKU_PROFILE)")
		if err := parse(fs, args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("work ディレクトリを指定してください")
		}
		p, err := loadProfileOpt(*profilePath)
		if err != nil {
			return err
		}
		var packOpts []workspace.PackOption
		if p != nil {
			packOpts = append(packOpts, workspace.WithOutput(&p.Output))
		}
		return workspace.Pack(fs.Arg(0), *out, packOpts...)
	case "blocks":
		fs := flag.NewFlagSet("blocks", flag.ExitOnError)
		all := fs.Bool("all", false, "also show non-translatable blocks")
		if err := parse(fs, args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return fmt.Errorf("work ディレクトリを指定してください")
		}
		return cmdBlocks(fs.Arg(0), *all)
	default:
		usage()
		return fmt.Errorf("不明なサブコマンド: %s", cmd)
	}
}

// parse reorders the arguments so that flags appearing after positional arguments are still parsed.
func parse(fs *flag.FlagSet, args []string) error {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		if strings.HasPrefix(args[i], "-") && args[i] != "-" && args[i] != "--" {
			flags = append(flags, args[i])
			if name := strings.TrimLeft(args[i], "-"); !strings.Contains(name, "=") {
				if f := fs.Lookup(name); f != nil && !isBoolFlag(f) && i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
			continue
		}
		pos = append(pos, args[i])
	}
	if err := fs.Parse(append(flags, pos...)); err != nil {
		return err
	}
	return nil
}

func isBoolFlag(f *flag.Flag) bool {
	bf, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && bf.IsBoolFlag()
}

// runTranslate parses flags and runs the one-shot translate command.
func runTranslate(args []string) error {
	fs := flag.NewFlagSet("translate", flag.ExitOnError)
	out := fs.String("o", "", "output epub (required)")
	work := fs.String("work", "", "work directory (default: <epub basename>.work)")
	only := fs.String("only", "", "substring match on target files (e.g. ch03)")
	workers := fs.Int("concurrency", 0, "number of workers (default: HONYAKU_CONCURRENCY)")
	profilePath := fs.String("profile", "", "profile YAML (default: HONYAKU_PROFILE)")
	if err := parse(fs, args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("epub ファイルを 1 つ指定してください")
	}
	if *out == "" {
		return fmt.Errorf("-o で出力 epub を指定してください")
	}
	p, err := loadProfileOpt(*profilePath)
	if err != nil {
		return err
	}
	src := fs.Arg(0)
	workDir := *work
	if workDir == "" {
		workDir = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)) + ".work"
	}
	return cmdTranslate(src, workDir, *out, p, pipeline.Options{
		Only:        *only,
		Concurrency: *workers,
	})
}

// cmdTranslate runs the full pipeline in one shot: unpack → translate → pack.
func cmdTranslate(src, workDir, out string, p *profile.Profile, opts pipeline.Options) error {
	cfg, err := translate.FromEnv()
	if err != nil {
		return err
	}
	cfg = profileConfig(cfg, p)
	if opts.Concurrency > 0 {
		cfg.Concurrency = opts.Concurrency
	}
	opts.Work = workDir
	opts.Concurrency = cfg.Concurrency
	opts.Profile = p

	skipRx, err := profileSkipRx(p)
	if err != nil {
		return err
	}
	if _, err := os.Stat(workDir); os.IsNotExist(err) {
		if err := cmdUnpack(src, workDir, skipRx); err != nil {
			return fmt.Errorf("unpack: %w", err)
		}
	} else {
		slog.Info(fmt.Sprintf("既存の %s を再利用します (レジューム)", workDir))
	}
	if err := pipeline.Run(cmdCtx(), cfg, opts); err != nil {
		return fmt.Errorf("translate: %w", err)
	}
	var packOpts []workspace.PackOption
	if p != nil {
		packOpts = append(packOpts, workspace.WithOutput(&p.Output))
	}
	if err := workspace.Pack(workDir, out, packOpts...); err != nil {
		return fmt.Errorf("pack: %w", err)
	}
	slog.Info(fmt.Sprintf("完了: %s", out))
	return nil
}

// cmdLint re-runs the translation-specific lint over already translated
// chunks and refreshes work/report.md.
func cmdLint(work string) error {
	doc, err := docmodel.Load(filepath.Join(work, "doc.json"))
	if err != nil {
		return err
	}
	chunks := chunker.Build(doc, 0, 0)
	return pipeline.FinalizeReport(work, chunks, filepath.Join(work, "chunks"), nil)
}

func cmdUnpack(src, work string, skipRx *regexp.Regexp) error {
	book, err := epub.Open(src)
	if err != nil {
		return err
	}
	err = workspace.Unpack(book, src, work, workspace.WithSkipRx(skipRx))
	if err != nil {
		return err
	}
	doc, err := workspace.LoadDoc(work)
	if err != nil {
		return err
	}
	printDocStats(doc)
	return nil
}

func cmdBlocks(work string, all bool) error {
	doc, err := workspace.LoadDoc(work)
	if err != nil {
		return err
	}
	for _, f := range doc.Files {
		slog.Info(fmt.Sprintf("== %s (%s)", f.Path, f.Title))
		for _, b := range f.Blocks {
			if !all && !b.Translatable {
				continue
			}
			t := b.Text
			if len(t) > previewLen {
				t = t[:previewLen] + "…"
			}
			mark := "+"
			if !b.Translatable {
				mark = "-"
			}
			slog.Info(fmt.Sprintf("%s %s [%s] %s", mark, b.ID, b.Kind, t))
		}
	}
	return nil
}

func printDocStats(doc *docmodel.Document) {
	files, blocks, tr := 0, 0, 0
	for _, f := range doc.Files {
		files++
		for _, b := range f.Blocks {
			blocks++
			if b.Translatable {
				tr++
			}
		}
	}
	slog.Info(fmt.Sprintf("%s: %s ファイル, %s ブロック (翻訳対象 %s)",
		doc.Source, strconv.Itoa(files), strconv.Itoa(blocks), strconv.Itoa(tr)))
}
