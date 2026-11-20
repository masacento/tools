package classify

import (
	"os"
	"strings"
	"testing"
)

func TestBuildUserPrompt(t *testing.T) {
	stubs := []ChapterStub{
		{Index: 0, Title: "Cover", Head: ""},
		{Index: 1, Title: "Introduction", Head: "This is the introduction."},
		{Index: 2, Title: "Chapter 1: The Beginning", Head: "It was a dark and stormy night."},
	}
	got := BuildUserPrompt(stubs)
	want, err := os.ReadFile("../../testdata/expected_user_prompt.txt")
	if err != nil {
		t.Fatalf("failed to read expected snapshot: %v", err)
	}
	if strings.TrimSpace(got) != strings.TrimSpace(string(want)) {
		t.Errorf("BuildUserPrompt output does not match snapshot.\nGot:\n%s\n", got)
	}
}
