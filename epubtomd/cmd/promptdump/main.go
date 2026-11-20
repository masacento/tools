package main

import (
	"encoding/json"
	"fmt"
	"os"

	"epubtomd/internal/classify"
)

func main() {
	stubs := []classify.ChapterStub{
		{Index: 0, Title: "Cover", Head: ""},
		{Index: 1, Title: "Introduction", Head: "This book is about..."},
		{Index: 2, Title: "Chapter 1: The Start", Head: "Once upon a time..."},
		{Index: 3, Title: "Chapter 2: The Middle", Head: "Things got interesting."},
		{Index: 4, Title: "Afterword", Head: "Thank you for reading."},
	}

	fmt.Println("=== SYSTEM PROMPT ===")
	fmt.Println(classify.BuildSystemPrompt())
	fmt.Println()
	fmt.Println("=== USER PROMPT ===")
	fmt.Println(classify.BuildUserPrompt(stubs))
	fmt.Println()
	fmt.Println("=== MESSAGES JSON ===")
	msgs := classify.BuildClassifyMessages(stubs)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(msgs)
}
