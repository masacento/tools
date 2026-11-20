// Package profile loads translation profiles (YAML) that customize the
// pipeline: prompts and style, glossary, chunking, LLM connection, lint,
// unpack filtering, and EPUB output layout (vertical writing).
//
// A profile file only needs to set the fields it wants to override; every
// field has a built-in default that matches the previous hard-coded behavior.
package profile

import (
	"fmt"
	"os"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/masacento/honyaku/internal/glossary"
)

// Style groups the writing-style settings that shape the system prompt.
type Style struct {
	Preset            string   `yaml:"preset"`             // nonfiction (default) | novel | technical
	Tone              string   `yaml:"tone"`               // である調 (default) | ですます調
	Rules             []string `yaml:"rules"`              // extra style rules appended to the system prompt
	SystemPromptExtra string   `yaml:"system_prompt_extra"` // free-form text appended to the system prompt
}

// Prompt allows overriding the built-in system prompt. An explicit system
// prompt disables style composition (Style is ignored) — for advanced use.
type Prompt struct {
	System string `yaml:"system"`
}

// Glossary points at the term table and adds profile-fixed terms. Static
// terms win over work/glossary.yml entries with the same surface.
type Glossary struct {
	Path   string         `yaml:"path"`   // default: work/glossary.yml
	Static []glossary.Term `yaml:"static"` // profile-fixed terms
}

// Chunk overrides the chunker sizes (runes).
type Chunk struct {
	TargetChars int `yaml:"target_chars"` // default 2000
	MaxChars    int `yaml:"max_chars"`    // default 3200
}

// LLM overrides the API connection (env vars HONYAKU_* are the fallback).
// The API key always comes from the environment, never from the profile.
type LLM struct {
	BaseURL         string   `yaml:"base_url"`
	Model           string   `yaml:"model"`
	Temperature     *float64 `yaml:"temperature"`
	MaxOutputTokens int      `yaml:"max_output_tokens"`
}

// Retry overrides the fix-loop retry count.
type Retry struct {
	MaxAttempts int `yaml:"max_attempts"` // default 1
}

// Lint disables deterministic lint rules (by rule name).
type Lint struct {
	DisabledRules []string `yaml:"disabled_rules"`
}

// Input customizes the unpack stage.
type Input struct {
	SkipFileRegex string `yaml:"skip_file_regex"` // files matching this are marked untranslatable
}

// Output controls the EPUB layout (applied at pack time).
type Output struct {
	WritingMode string `yaml:"writing_mode"` // "" (keep original) | horizontal-tb | vertical-rl
	Direction   string `yaml:"direction"`    // "" (keep original) | ltr | rtl
	Font        string `yaml:"font"`         // font-family to inject ("" keeps the original)
}

// Profile is one translation profile.
type Profile struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	SourceLang  string   `yaml:"source_lang"`
	TargetLang  string   `yaml:"target_lang"`
	Style       Style    `yaml:"style"`
	Prompt      Prompt   `yaml:"prompt"`
	Glossary    Glossary `yaml:"glossary"`
	Chunk       Chunk    `yaml:"chunk"`
	LLM         LLM      `yaml:"llm"`
	Retry       Retry    `yaml:"retry"`
	Lint        Lint     `yaml:"lint"`
	Input       Input    `yaml:"input"`
	Output      Output   `yaml:"output"`
}

// Load reads and validates a profile YAML file.
func Load(path string) (*Profile, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("profile を読めない: %w", err)
	}
	var p Profile
	if err := yaml.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("%s を解釈できない: %w", path, err)
	}
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &p, nil
}

// Validate checks enum values and cross-field consistency.
func (p *Profile) Validate() error {
	switch p.Output.WritingMode {
	case "", "horizontal-tb", "vertical-rl", "vertical-lr":
	default:
		return fmt.Errorf("output.writing_mode が不正: %s", p.Output.WritingMode)
	}
	switch p.Output.Direction {
	case "", "ltr", "rtl":
	default:
		return fmt.Errorf("output.direction が不正: %s", p.Output.Direction)
	}
	switch p.Style.Preset {
	case "", "nonfiction", "novel", "technical":
	default:
		return fmt.Errorf("style.preset が不正: %s", p.Style.Preset)
	}
	switch p.Style.Tone {
	case "", "である調", "ですます調":
	default:
		return fmt.Errorf("style.tone が不正: %s", p.Style.Tone)
	}
	if p.Chunk.MaxChars > 0 && p.Chunk.TargetChars > 0 && p.Chunk.TargetChars > p.Chunk.MaxChars {
		return fmt.Errorf("chunk.target_chars が chunk.max_chars を超えている")
	}
	return nil
}

// SystemPrompt composes the system prompt from the profile. An explicit
// prompt.system wins; otherwise the built-in base is adjusted by style.
// base is the default (built-in) system prompt.
func (p *Profile) SystemPrompt(base string) string {
	if p == nil {
		return base
	}
	if p.Prompt.System != "" {
		return p.Prompt.System
	}
	var sb strings.Builder
	sb.WriteString(base)
	var extra []string
	switch p.Style.Tone {
	case "ですます調":
		extra = append(extra, "- 本文はですます調 (丁寧体) で書く")
	case "である調":
		extra = append(extra, "- 本文はである調 (常体) で書く")
	}
	switch p.Style.Preset {
	case "novel":
		extra = append(extra, "この書籍は小説 (フィクション) である。", "- 会話文は日本の小説の慣習に従い鉤括弧「」で括る", "- 地の文は文学的で自然な日本語にする")
	case "technical":
		extra = append(extra, "この書籍は技術書である。", "- 技術用語は業界で定着したカタカナ語・漢字語を使う", "- コードやコマンドの表記は原文に従う")
	case "nonfiction":
		extra = append(extra, "この書籍は技術・ビジネス系のノンフィクションである。", "- 技術用語は業界で定着したカタカナ語・漢字語を使う", "- 訳語はチャンク全体で一貫させる")
	}
	for _, r := range p.Style.Rules {
		extra = append(extra, "- "+r)
	}
	if len(extra) > 0 {
		sb.WriteString("\n\n" + strings.Join(extra, "\n"))
	}
	if s := strings.TrimSpace(p.Style.SystemPromptExtra); s != "" {
		sb.WriteString("\n\n" + s)
	}
	return sb.String()
}
