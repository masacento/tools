package translate

import (
	"testing"

	"github.com/masacento/honyaku/internal/chunker"
)

func chunk() chunker.Chunk {
	return chunker.Chunk{
		ID:   "ch01.html#c0000",
		File: "OEBPS/ch01.html",
		Blocks: []chunker.ChunkBlock{
			{ID: "ch01.html#b0000", Ordinal: 0, Kind: "h1", Text: "The Title"},
			{ID: "ch01.html#b0001", Ordinal: 1, Kind: "p", Text: "A ⟦0⟧promise⟦/0⟧ is kept."},
		},
	}
}

func TestParseResultOK(t *testing.T) {
	raw := `説明文 {"blocks":[{"id":0,"ja":"見出し"},{"id":1,"ja":"⟦0⟧約束⟦/0⟧は守られる。"}]} 末尾`
	res, err := parseResult(chunk(), raw)
	if err != nil {
		t.Fatal(err)
	}
	if res.Ja[0] != "見出し" {
		t.Errorf("b0 = %q", res.Ja[0])
	}
	if res.Ja[1] != "⟦0⟧約束⟦/0⟧は守られる。" {
		t.Errorf("b1 = %q", res.Ja[1])
	}
}

func TestParseResultStringID(t *testing.T) {
	raw := `{"blocks":[{"id":"0","ja":"見出し"},{"id":"1","ja":"訳"}]}`
	if _, err := parseResult(chunk(), raw); err != nil {
		t.Fatal(err)
	}
}

func TestParseResultMissingIndex(t *testing.T) {
	raw := `{"blocks":[{"id":0,"ja":"見出し"}]}`
	if _, err := parseResult(chunk(), raw); err == nil {
		t.Error("欠落を検出できていない")
	}
}

func TestParseResultDuplicateIndex(t *testing.T) {
	raw := `{"blocks":[{"id":0,"ja":"a"},{"id":0,"ja":"b"},{"id":1,"ja":"c"}]}`
	if _, err := parseResult(chunk(), raw); err == nil {
		t.Error("重複を検出できていない")
	}
}

func TestParseResultOutOfRange(t *testing.T) {
	raw := `{"blocks":[{"id":0,"ja":"a"},{"id":1,"ja":"b"},{"id":7,"ja":"c"}]}`
	if _, err := parseResult(chunk(), raw); err == nil {
		t.Error("範囲外の番号を検出できていない")
	}
}
