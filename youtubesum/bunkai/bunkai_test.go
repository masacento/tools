package bunkai

import (
	"os"
	"testing"
)

var benchText string

func init() {
	data, err := os.ReadFile("../reference/ja_secon_dev_static_embedding_japanese.txt")
	if err != nil {
		// Use a fallback test text
		benchText = "こんにちは。ありがとう。今日は天気がいいですね。明日も晴れるといいな。"
	} else {
		benchText = string(data)
	}
}

func BenchmarkSegment(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Segment(benchText)
	}
}

func BenchmarkSegmentSentences(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		SegmentSentences(benchText)
	}
}
