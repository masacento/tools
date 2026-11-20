package classify

import (
	"testing"
)

func TestParseLLMResponse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantLen int
		wantErr bool
	}{
		{
			name:    "valid json",
			input:   `{"decisions":[{"index":0,"kind":"skip","title":"Cover"},{"index":1,"kind":"chapter","title":"Intro"}]}`,
			wantLen: 2,
			wantErr: false,
		},
		{
			name:    "with markdown fences",
			input:   "```json\n{\"decisions\":[{\"index\":0,\"kind\":\"front\"}]}\n```",
			wantLen: 1,
			wantErr: false,
		},
		{
			name:    "invalid json",
			input:   `not json`,
			wantLen: 0,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLLMResponse(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseLLMResponse() error = %v, wantErr %v", err, tt.wantErr)
			}
			if len(got) != tt.wantLen {
				t.Errorf("parseLLMResponse() len = %d, want %d", len(got), tt.wantLen)
			}
		})
	}
}
