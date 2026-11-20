package youtube

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/hum/vcat"
)

func TestChapters(t *testing.T) {
	description := `
this is the description
00:00:00 Introductions
00:05:29 What is Chapter?
00:16:12 A New Chapter
00:19:40 Closing
please subscribe this channel
`

	expectedChapters := []Chapter{
		{Start: 0, Title: "Introductions"},
		{Start: 5*time.Minute + 29*time.Second, Title: "What is Chapter?"},
		{Start: 16*time.Minute + 12*time.Second, Title: "A New Chapter"},
		{Start: 19*time.Minute + 40*time.Second, Title: "Closing"},
	}

	video := Video{Description: description}
	chapters := video.Chapters()

	if !reflect.DeepEqual(chapters, expectedChapters) {
		t.Errorf("Expected %v, but got %v", expectedChapters, chapters)
	}
}

func TestChapterTranscript(t *testing.T) {
	transcript := []vcat.TranscriptTextChunk{
		{Start: "00:00:00", Text: "Welcome to the video."},
		{Start: "00:02:15", Text: "Introduction to the topic."},
		{Start: "00:05:29", Text: "This is the chapter about chapters."},
		{Start: "00:10:00", Text: "Detailed explanation of the topic."},
		{Start: "00:16:12", Text: "A new chapter begins here."},
		{Start: "00:18:45", Text: "Summary of the new chapter."},
		{Start: "00:19:40", Text: "And now we are closing."},
		{Start: "00:21:00", Text: "Final thoughts and goodbye."},
	}

	video := Video{
		Description: `
this is the description
00:00:00 Introductions
00:05:29 What is Chapter?
00:16:12 A New Chapter
00:19:40 Closing
please subscribe this channel
`,
		Transcript:    transcript,
		LengthSeconds: 1300,
	}

	chapter := Chapter{Start: 5*time.Minute + 29*time.Second, Title: "What is Chapter?"}
	expectedTranscript := "## What is Chapter? (00:05:29)\n\nThis is the chapter about chapters. Detailed explanation of the topic. "

	result := video.ChapterTranscript(chapter, "")

	if result != expectedTranscript {
		t.Errorf("Expected %q, but got %q", expectedTranscript, result)
	}
}

func TestTranscriptFile(t *testing.T) {
	// Load the transcript.json file
	f, err := os.Open("testdata/transcript.json")
	if err != nil {
		t.Fatalf("Failed to read transcript.json: %v", err)
	}
	defer f.Close()
	transcript := []vcat.TranscriptTextChunk{}
	err = json.NewDecoder(f).Decode(&transcript)
	if err != nil {
		t.Fatalf("Failed to decode transcript.json: %v", err)
	}
	v := Video{
		Title: "Test Video",
		URL:   "https://www.youtube.com/watch?v=D7BzTxVVMuw",
		Description: `0:00:00 - start
0:15:36 - swyx: Why Agent Engineering
0:27:23 - AI Snake Oil: Building and evaluating AI Agents
0:47:17 - Gemini: Going deep on Gemini Deep Research
1:02:23 - Anthropic: How We Build Effective Agents
1:17:30 - Sierra: The Agent Development Life Cycle
1:36:07 - Morgan Stanley: What RL Means for Agents
2:53:39 - Jane Street: Building AI-Powered Developer Tools at Jane Street
3:10:51 - Bloomberg: Challenges to Scaling Agents for Generative AI Products
3:30:29 - Brightwave: Knowledge Agents for Finance Workflows
5:07:34 - Windsurf:  Agents are built at the fringe: getting from 90 to 100
5:46:59 - SuperDial: Voice AI: Your Bot Isn't Special
5:28:06 - Method/OpenPipe: How we scaled 500m AI agents in production with 2 engineers
6:06:12 - Ramp: AI Agents: the Bitter Lesson
7:06:33 - OpenAI: Creating Agents that Co-Create
7:30:48 - Gemini: The Next AI Engineers
7:52:26 - Meta: What does it take to build a personal, local, private AI Agent that augments you deeply?
`,
		LengthSeconds: 30395,
		Transcript:    transcript,
	}

	chapters := v.Chapters()
	for _, chapter := range chapters {
		content := v.ChapterTranscript(chapter, "")
		t.Logf("Chapter %s: %v", "", len(content))
		if len(content) == 0 {
			t.Fatalf("Chapter %s is empty", chapter.Title)
		}
	}

}

// min returns the smaller of x or y
func min(x, y int) int {
	if x < y {
		return x
	}
	return y
}
