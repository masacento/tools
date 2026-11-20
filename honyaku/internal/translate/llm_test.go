package translate

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPLLMComplete(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody chatRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("request decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"x\":1}"}}],"usage":{"prompt_tokens":7,"completion_tokens":3}}`))
	}))
	defer srv.Close()

	llm := NewHTTPLLM(Config{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"})
	out, u, err := llm.Complete(context.Background(), CompletionRequest{System: "s", User: "u"})
	if err != nil {
		t.Fatal(err)
	}
	if out != `{"x":1}` {
		t.Errorf("content = %q", out)
	}
	if u.Calls != 1 || u.PromptTokens != 7 || u.CompletionTokens != 3 {
		t.Errorf("usage = %+v", u)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q", gotPath)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("auth = %q", gotAuth)
	}
	if gotBody.Model != "test-model" || len(gotBody.Messages) != 2 {
		t.Errorf("request body = %+v", gotBody)
	}
	if gotBody.ResponseFormat == nil || gotBody.ResponseFormat.Type != "json_object" {
		t.Errorf("response_format = %+v", gotBody.ResponseFormat)
	}
}

func TestHTTPLLMError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"bad key"}}`))
	}))
	defer srv.Close()

	llm := NewHTTPLLM(Config{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	if _, _, err := llm.Complete(context.Background(), CompletionRequest{}); err == nil {
		t.Fatal("エラーを検出できていない")
	}
}
