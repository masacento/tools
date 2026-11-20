package classify

import (
	"encoding/json"
	"strings"
)

const systemPrompt = `You are an assistant that classifies chapters extracted from an EPUB.
Based on each chapter's title and opening text, return one of the following:

- chapter: a standalone body chapter
- front:   front matter such as overture, preface, introduction, dedication, epigraph, or table of contents
- back:    back matter such as afterword, commentary, acknowledgements, appendix, references, or index
- skip:    items that should not be included in the output, such as cover, title page, copyright, author bio, or colophon. Untitled pages that contain only a single image (e.g. COVER) must be skip.
- merge_prev: continuation of the previous chapter (page split or sub-chapter)

Rules:
- Skip chapters that are mostly empty title pages (title only).
- Even if the text is short, clearly front/back matter should be classified as front/back.
- The title field should contain a sanitized title suitable for filenames (minimal symbols).`

func BuildSystemPrompt() string {
	return systemPrompt
}

func BuildUserPrompt(stubs []ChapterStub) string {
	var b strings.Builder
	b.WriteString("Classify the following chapters and return the result as JSON.\n\n")
	data, _ := json.MarshalIndent(stubs, "", "  ")
	b.Write(data)
	b.WriteByte('\n')
	return b.String()
}

func BuildClassifyMessages(stubs []ChapterStub) []ChatMsg {
	return []ChatMsg{
		{Role: "system", Content: BuildSystemPrompt()},
		{Role: "user", Content: BuildUserPrompt(stubs)},
	}
}
