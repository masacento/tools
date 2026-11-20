package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/masacento/honyaku/internal/usage"
)

// requestTimeout bounds a single chat completion call.
const (
	requestTimeout   = 10 * time.Minute
	maxResponseBytes = 32 << 20 // 32 MiB cap on response bodies
)

// CompletionRequest is a single chat completion request.
type CompletionRequest struct {
	System          string
	User            string
	Temperature     *float64 // nil → API default
	MaxOutputTokens int      // 0 → API default
}

// LLM performs chat completions. Implement this to fake the model in tests.
type LLM interface {
	Complete(ctx context.Context, req CompletionRequest) (string, usage.Usage, error)
}

// HTTPLLM calls an OpenAI-compatible /chat/completions endpoint.
type HTTPLLM struct {
	BaseURL string // e.g. https://api.moonshot.ai/v1
	APIKey  string
	Model   string
	HTTP    *http.Client
}

// NewHTTPLLM builds an HTTP-backed LLM from the configuration.
func NewHTTPLLM(cfg Config) *HTTPLLM {
	return &HTTPLLM{
		BaseURL: cfg.BaseURL,
		APIKey:  cfg.APIKey,
		Model:   cfg.Model,
		HTTP:    &http.Client{Timeout: requestTimeout},
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponseFormat struct {
	Type string `json:"type"` // "json_object"
}

type chatRequest struct {
	Model          string              `json:"model"`
	Messages       []chatMessage       `json:"messages"`
	ResponseFormat *chatResponseFormat `json:"response_format,omitempty"`
	Temperature    *float64            `json:"temperature,omitempty"`
	MaxTokens      int                 `json:"max_tokens,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage,omitempty"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// PermanentError is an API error that retrying cannot fix (auth rejected,
// permission denied). The pipeline aborts the whole run on it.
type PermanentError struct {
	Status int
	Body   string
}

func (e *PermanentError) Error() string {
	return fmt.Sprintf("API がステータス %d を返した (リトライ不能): %.300s", e.Status, e.Body)
}

// Complete performs one chat completion and returns the assistant content
// plus the token usage reported by the API (zero if the API omits it).
func (h *HTTPLLM) Complete(ctx context.Context, req CompletionRequest) (string, usage.Usage, error) {
	body, err := json.Marshal(chatRequest{
		Model: h.Model,
		Messages: []chatMessage{
			{Role: "system", Content: req.System},
			{Role: "user", Content: req.User},
		},
		ResponseFormat: &chatResponseFormat{Type: "json_object"},
		Temperature:    req.Temperature,
		MaxTokens:      req.MaxOutputTokens,
	})
	if err != nil {
		return "", usage.Usage{}, err
	}
	endpoint := strings.TrimSuffix(h.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", usage.Usage{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+h.APIKey)

	httpResp, err := h.httpDo(ctx, httpReq)
	if err != nil {
		return "", usage.Usage{}, fmt.Errorf("API 呼び出しに失敗: %w", err)
	}
	defer httpResp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(httpResp.Body, maxResponseBytes))
	if err != nil {
		return "", usage.Usage{}, fmt.Errorf("応答を読めない: %w", err)
	}
	if httpResp.StatusCode != http.StatusOK {
		if httpResp.StatusCode == http.StatusUnauthorized || httpResp.StatusCode == http.StatusForbidden {
			return "", usage.Usage{}, &PermanentError{Status: httpResp.StatusCode, Body: string(respBody)}
		}
		return "", usage.Usage{}, fmt.Errorf("API がステータス %d を返した: %.300s", httpResp.StatusCode, respBody)
	}
	var parsed chatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return "", usage.Usage{}, fmt.Errorf("応答 JSON を解釈できない: %w: %.300s", err, respBody)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", usage.Usage{}, fmt.Errorf("API エラー: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", usage.Usage{}, fmt.Errorf("API が選択肢を返さなかった")
	}
	u := usage.Usage{Calls: 1}
	if parsed.Usage != nil {
		u.PromptTokens = parsed.Usage.PromptTokens
		u.CompletionTokens = parsed.Usage.CompletionTokens
	}
	return parsed.Choices[0].Message.Content, u, nil
}

func (h *HTTPLLM) httpDo(_ context.Context, req *http.Request) (*http.Response, error) {
	client := h.HTTP
	if client == nil {
		client = &http.Client{Timeout: requestTimeout}
	}
	return client.Do(req)
}
