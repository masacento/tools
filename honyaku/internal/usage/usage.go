// Package usage tracks LLM token consumption. Per-chunk usage is persisted
// in the chunk result files, so totals can be re-aggregated after an
// interrupted run.
package usage

import "encoding/json"

// Usage is the token consumption of one or more LLM calls.
type Usage struct {
	Calls            int `json:"calls"`
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// Add folds another usage record into u.
func (u *Usage) Add(o Usage) {
	u.Calls += o.Calls
	u.PromptTokens += o.PromptTokens
	u.CompletionTokens += o.CompletionTokens
}

// Total is the combined token count.
func (u Usage) Total() int { return u.PromptTokens + u.CompletionTokens }

// Sum aggregates a map of usage records (e.g. keyed by chunk ID).
func Sum(all map[string]Usage) Usage {
	var out Usage
	for _, u := range all {
		out.Add(u)
	}
	return out
}

// String renders a compact summary line.
func (u Usage) String() string {
	b, _ := json.Marshal(u)
	return string(b)
}
