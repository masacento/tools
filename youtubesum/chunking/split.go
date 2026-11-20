package chunking

import (
	"log"
	"math"

	"github.com/masacento/youtubesum/bunkai"
)

func Split(text string, chunkSize int) []string {
	tk := MustNewTokenizer("gpt-4")
	totaltokens := tk.CountToken(text)

	if chunkSize <= 0 {
		return []string{text}
	}

	if totaltokens < chunkSize {
		return []string{text}
	}

	n := int(math.Ceil(float64(totaltokens) / float64(chunkSize)))
	if n < 1 {
		n = 1
	}
	targetChunk := totaltokens / n
	// targetChunk = int(float64(targetChunk) * 1.05)

	log.Printf("totisize: %v\n", len(text))
	log.Printf("totaltokens: %v\n", totaltokens)
	log.Printf("chunkSize: %v\n", chunkSize)
	log.Printf("n: %v\n", n)
	log.Printf("targetChunk: %v\n", targetChunk)

	sentences := bunkai.SegmentSentences(text)
	chunkTokens := 0
	chunks := make([]string, 0, n)
	currentChunk := ""
	chunkIndex := 0

	for _, s := range sentences {
		sentenceTokens := tk.CountToken(s)

		// Last chunk: pack the remainder (no further splitting).
		if chunkIndex >= n-1 {
			if currentChunk != "" {
				currentChunk += " "
			}
			currentChunk += s
			chunkTokens += sentenceTokens
			continue
		}

		// Check if adding this sentence would exceed the target (except last chunk).
		if chunkTokens+sentenceTokens > targetChunk && currentChunk != "" {
			// Save current chunk and start new one
			chunks = append(chunks, currentChunk)
			chunkIndex++
			currentChunk = s
			chunkTokens = sentenceTokens
		} else {
			// Add sentence to current chunk
			if currentChunk != "" {
				currentChunk += " "
			}
			currentChunk += s
			chunkTokens += sentenceTokens
		}
	}

	// Don't forget to add the last chunk
	if currentChunk != "" {
		chunks = append(chunks, currentChunk)
	}

	return chunks
}
