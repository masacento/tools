package main

import (
	"fmt"
	"os"
	"epubtomd/internal/classify"
)

func main() {
	stubs := []classify.ChapterStub{
		{Index: 0, Title: "Cover", Head: ""},
		{Index: 1, Title: "Introduction", Head: "This is the introduction."},
		{Index: 2, Title: "Chapter 1: The Beginning", Head: "It was a dark and stormy night."},
	}
	got := classify.BuildUserPrompt(stubs)
	want, _ := os.ReadFile("testdata/expected_user_prompt.txt")
	fmt.Printf("GOT len=%d\n%q\n", len(got), got)
	fmt.Printf("WANT len=%d\n%q\n", len(want), string(want))
	for i := 0; i < len(got) && i < len(want); i++ {
		if got[i] != want[i] {
			fmt.Printf("DIFF at %d: got=%q want=%q\n", i, got[i], want[i])
			break
		}
	}
	if len(got) != len(want) {
		fmt.Printf("LEN DIFF: got=%d want=%d\n", len(got), len(want))
	}
}
