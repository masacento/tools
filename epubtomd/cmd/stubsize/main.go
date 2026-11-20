package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"unicode"

	"epubtomd/internal/classify"
	"epubtomd/internal/convert"
	"epubtomd/internal/epub"
)

func sanitizeHead(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	inSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			inSpace = true
		} else {
			if inSpace {
				b.WriteByte(' ')
				inSpace = false
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func main() {
	book, err := epub.Open("Air Guitar Essays on Art D.epub")
	if err != nil {
		fmt.Println("Error:", err)
		return
	}
	defer book.Close()

	stubs := make([]classify.ChapterStub, 0, len(book.Chapters))
	for _, rc := range book.Chapters {
		md, _ := convert.ToMarkdown(rc.HTML, convert.Options{KeepImages: false})
		head := md
		if len(head) > 50 {
			head = head[:50]
		}
		head = sanitizeHead(head)
		stubs = append(stubs, classify.ChapterStub{
			Index: rc.Index,
			Title: rc.Title,
			Head:  head,
		})
	}

	msgs := classify.BuildClassifyMessages(stubs)
	reqBody := map[string]any{
		"model":    "Gemma-4-E4B-it-GGUF",
		"messages": msgs,
		"max_tokens": 1024,
	}
	data, _ := json.Marshal(reqBody)
	fmt.Printf("Request size: %d bytes\n", len(data))

	baseURL := os.Getenv("OPENAI_BASE_URL")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	apiKey := os.Getenv("OPENAI_API_KEY")

	req, _ := http.NewRequest("POST", baseURL+"/chat/completions", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+apiKey)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("HTTP error:", err)
		return
	}
	defer resp.Body.Close()

	var buf bytes.Buffer
	buf.ReadFrom(resp.Body)
	fmt.Printf("Status: %d\nBody: %s\n", resp.StatusCode, buf.String())
}
