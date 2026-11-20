package classify

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

var classifySchema = json.RawMessage(`{
  "type": "object",
  "properties": {
    "decisions": {
      "type": "array",
      "items": {
        "type": "object",
        "required": ["index", "kind"],
        "properties": {
          "index": {"type": "integer"},
          "kind": {"type": "string", "enum": ["chapter","front","back","skip","merge_prev"]},
          "title": {"type": "string"}
        }
      }
    }
  },
  "required": ["decisions"]
}`)

func WithLLM(ctx context.Context, apiKey, model string, stubs []ChapterStub) ([]Decision, error) {
	if len(stubs) == 0 {
		return nil, nil
	}

	client := &OpenAIClient{
		APIKey: apiKey,
		Model:  model,
	}

	var allDecisions []Decision
	batchSize := 50
	for i := 0; i < len(stubs); i += batchSize {
		end := i + batchSize
		if end > len(stubs) {
			end = len(stubs)
		}
		batch := stubs[i:end]
		msgs := BuildClassifyMessages(batch)

		content, err := client.Chat(ctx, msgs)
		if err != nil {
			return nil, err
		}

		decisions, err := parseLLMResponse(content)
		if err != nil {
			return nil, err
		}
		allDecisions = append(allDecisions, decisions...)
	}

	return allDecisions, nil
}

type llmResult struct {
	Decisions []struct {
		Index int    `json:"index"`
		Kind  string `json:"kind"`
		Title string `json:"title"`
	} `json:"decisions"`
}

type rawDecision struct {
	Index          int    `json:"index"`
	Kind           string `json:"kind"`
	Classification string `json:"classification"`
	Title          string `json:"title"`
}

func parseLLMResponse(content string) ([]Decision, error) {
	content = trimJSONFence(content)

	// Try object form: {"decisions": [...]}
	var res llmResult
	if err := json.Unmarshal([]byte(content), &res); err == nil {
		return convertDecisions(res.Decisions), nil
	}

	// Try array form: [{"index":...}] or [{"index":..., "classification":...}]
	var arr []rawDecision
	if err := json.Unmarshal([]byte(content), &arr); err != nil {
		return nil, fmt.Errorf("failed to parse LLM JSON: %w", err)
	}
	return convertRawDecisions(arr), nil
}

func convertDecisions(items []struct {
	Index int    `json:"index"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
}) []Decision {
	decisions := make([]Decision, 0, len(items))
	for _, d := range items {
		kind := normalizeKind(d.Kind)
		decisions = append(decisions, Decision{
			Index: d.Index,
			Kind:  kind,
			Title: d.Title,
			Why:   "llm",
		})
	}
	return decisions
}

func convertRawDecisions(items []rawDecision) []Decision {
	decisions := make([]Decision, 0, len(items))
	for _, d := range items {
		kindStr := d.Kind
		if kindStr == "" {
			kindStr = d.Classification
		}
		kind := normalizeKind(kindStr)
		decisions = append(decisions, Decision{
			Index: d.Index,
			Kind:  kind,
			Title: d.Title,
			Why:   "llm",
		})
	}
	return decisions
}

func normalizeKind(s string) Kind {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "chapter", "front", "back", "skip", "merge_prev":
		return Kind(s)
	default:
		return KindChapter
	}
}

func trimJSONFence(s string) string {
	s = strings.TrimSpace(s)
	s = jsonTrimPrefix(s, "```json")
	s = jsonTrimPrefix(s, "```")
	s = strings.TrimSpace(s)
	s = jsonTrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	return s
}

func jsonTrimPrefix(s, prefix string) string {
	if strings.HasPrefix(s, prefix) {
		start := len(prefix)
		for start < len(s) && (s[start] == '\n' || s[start] == '\r') {
			start++
		}
		return s[start:]
	}
	return s
}

func jsonTrimSuffix(s, suffix string) string {
	if strings.HasSuffix(s, suffix) {
		return s[:len(s)-len(suffix)]
	}
	return s
}
