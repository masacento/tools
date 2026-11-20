package chunking

import (
	"fmt"

	"github.com/pkoukk/tiktoken-go"
)

// Tokenizer represents a tokenizer instance that can count tokens
type Tokenizer struct {
	tke *tiktoken.Tiktoken
}

// NewTokenizer creates a new tokenizer instance for the specified model
func NewTokenizer(model string) (*Tokenizer, error) {
	tke, err := tiktoken.EncodingForModel(model)
	if err != nil {
		return nil, fmt.Errorf("encodingForModel: %v", err)
	}

	return &Tokenizer{
		tke: tke,
	}, nil
}

// CountToken counts the number of tokens in the given text
func (t *Tokenizer) CountToken(text string) int {
	tokens := t.tke.Encode(text, nil, nil)
	return len(tokens)
}

// Tokenize encodes the given text and returns the tokens
func (t *Tokenizer) Tokenize(text string) []int {
	return t.tke.Encode(text, nil, nil)
}

// MustNewTokenizer creates a new tokenizer instance or panics on error
func MustNewTokenizer(model string) *Tokenizer {
	tokenizer, err := NewTokenizer(model)
	if err != nil {
		panic(err)
	}
	return tokenizer
}
