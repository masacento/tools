package youtube

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestGenerateMarkdown(t *testing.T) {
	// Load test data from transcript.json
	data, err := os.ReadFile("testdata/transcript.json")
	if err != nil {
		t.Fatalf("Failed to read test data: %v", err)
	}

	// Parse the transcript JSON
	var transcript Transcript
	err = json.Unmarshal(data, &transcript)
	if err != nil {
		t.Fatalf("Failed to parse transcript JSON: %v", err)
	}

	// Create a test video with the transcript data
	video := &Video{
		Metadata: &VideoMetadata{
			VideoId:          "dvft0Gp9sEE",
			Title:            "How I Analyzed 10,000 Sales Calls with AI",
			Author:           "Test Channel",
			ShortDescription: "0:00 Introduction\n3:00 Problem Statement\n6:00 Solution Overview\n9:00 Results",
			ViewCount:        "100000",
			LengthSeconds:    "600", // 10 minutes
		},
		Transcript: &transcript,
	}

	// Generate markdown using Video.Markdown() method
	markdown := video.Markdown()

	// Basic validation tests
	if !strings.Contains(markdown, "# How I Analyzed 10,000 Sales Calls with AI") {
		t.Error("Markdown should contain the video title as header")
	}

	if !strings.Contains(markdown, "Author: Test Channel") {
		t.Error("Markdown should contain the author information")
	}

	if !strings.Contains(markdown, "URL: https://www.youtube.com/watch?v=dvft0Gp9sEE") {
		t.Error("Markdown should contain the video URL")
	}

	// Check for chapter headers
	if !strings.Contains(markdown, "## (1/4) Introduction (00:00:00)") {
		t.Error("Markdown should contain the first chapter")
	}

	if !strings.Contains(markdown, "## (2/4) Problem Statement (00:03:00)") {
		t.Error("Markdown should contain the second chapter")
	}

	// Check that transcript content is included
	if !strings.Contains(markdown, "i want to start with a question How many") {
		t.Error("Markdown should contain transcript text")
	}

	// Verify structure
	lines := strings.Split(markdown, "\n")
	if len(lines) < 10 {
		t.Error("Markdown should have multiple lines")
	}
}

func TestTranscriptChunks(t *testing.T) {
	// Load test data from transcript.json
	data, err := os.ReadFile("testdata/transcript.json")
	if err != nil {
		t.Fatalf("Failed to read test data: %v", err)
	}

	// Parse the transcript JSON
	var transcript Transcript
	err = json.Unmarshal(data, &transcript)
	if err != nil {
		t.Fatalf("Failed to parse transcript JSON: %v", err)
	}

	// Convert to TranscriptTextChunk format using the new method
	chunks := transcript.TranscriptChunks()

	// Validate chunks
	if len(chunks) == 0 {
		t.Error("Should have parsed transcript chunks")
	}

	// Check first chunk
	if len(chunks) > 0 {
		firstChunk := chunks[0]
		if firstChunk.Text == "" {
			t.Error("First chunk should have text")
		}
		if firstChunk.Start < 0 {
			t.Error("First chunk should have valid start time")
		}
		if firstChunk.End <= firstChunk.Start {
			t.Error("First chunk end time should be after start time")
		}
	}

	t.Logf("Parsed %d transcript chunks", len(chunks))
}

func TestParseTime(t *testing.T) {
	tests := []struct {
		input    string
		expected time.Duration
	}{
		{"00:00:00", 0},
		{"00:01:00", time.Minute},
		{"01:00:00", time.Hour},
		{"01:30:45", time.Hour + 30*time.Minute + 45*time.Second},
		{"1:30:45", time.Hour + 30*time.Minute + 45*time.Second},
		{"30:45", 30*time.Minute + 45*time.Second},
		{"invalid", 0},
		{"", 0},
	}

	for _, test := range tests {
		result := parseTime(test.input)
		if result != test.expected {
			t.Errorf("parseTime(%q) = %v, expected %v", test.input, result, test.expected)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		input    time.Duration
		expected string
	}{
		{0, "00:00:00"},
		{time.Minute, "00:01:00"},
		{time.Hour, "01:00:00"},
		{time.Hour + 30*time.Minute + 45*time.Second, "01:30:45"},
		{2*time.Hour + 5*time.Minute + 30*time.Second, "02:05:30"},
	}

	for _, test := range tests {
		result := formatDuration(test.input)
		if result != test.expected {
			t.Errorf("formatDuration(%v) = %q, expected %q", test.input, result, test.expected)
		}
	}
}

func TestGenerateMarkdownWithoutChapters(t *testing.T) {
	// Create a simple mock transcript JSON
	transcriptJSON := `{
		"actions": [{
			"updateEngagementPanelAction": {
				"content": {
					"transcriptRenderer": {
						"content": {
							"transcriptSearchPanelRenderer": {
								"body": {
									"transcriptSegmentListRenderer": {
										"initialSegments": [
											{
												"transcriptSegmentRenderer": {
													"startMs": "0",
													"endMs": "5000",
													"snippet": {
														"runs": [{"text": "Hello world"}]
													}
												}
											},
											{
												"transcriptSegmentRenderer": {
													"startMs": "900000",
													"endMs": "905000",
													"snippet": {
														"runs": [{"text": "More transcript content"}]
													}
												}
											}
										]
									}
								}
							}
						}
					}
				}
			}
		}]
	}`

	var transcript Transcript
	err := json.Unmarshal([]byte(transcriptJSON), &transcript)
	if err != nil {
		t.Fatalf("Failed to parse mock transcript JSON: %v", err)
	}

	// Create a video without chapter information in description
	video := &Video{
		Metadata: &VideoMetadata{
			VideoId:          "test123",
			Title:            "Test Video",
			Author:           "Test Author",
			ShortDescription: "This is a test video without chapters",
			ViewCount:        "1000",
			LengthSeconds:    "1200", // 20 minutes
		},
		Transcript: &transcript,
	}

	markdown := video.Markdown()

	// Should create a single "Transcript" section
	if !strings.Contains(markdown, "## Transcript") {
		t.Error("Should create a single 'Transcript' section")
	}

	// Should not create numbered chapters
	if strings.Contains(markdown, "Chapter 1") || strings.Contains(markdown, "Chapter 2") {
		t.Error("Should not create numbered chapters when no chapters are specified")
	}

	// Should contain transcript content
	if !strings.Contains(markdown, "Hello world") {
		t.Error("Should contain transcript text")
	}

	if !strings.Contains(markdown, "More transcript content") {
		t.Error("Should contain all transcript text in single section")
	}
}

func TestGenerateMarkdownEmptyTranscript(t *testing.T) {
	// Create an empty transcript
	transcript := &Transcript{}

	// Create a video with no transcript
	video := &Video{
		Metadata: &VideoMetadata{
			VideoId:          "empty123",
			Title:            "Empty Video",
			Author:           "Test Author",
			ShortDescription: "No transcript available",
			ViewCount:        "500",
			LengthSeconds:    "300",
		},
		Transcript: transcript,
	}

	markdown := video.Markdown()

	// Should still contain basic metadata
	if !strings.Contains(markdown, "# Empty Video") {
		t.Error("Should contain video title")
	}

	if !strings.Contains(markdown, "Author: Test Author") {
		t.Error("Should contain author")
	}

	// Should not create transcript section if no transcript
	if strings.Contains(markdown, "## Transcript") {
		t.Error("Should not create transcript section without transcript")
	}
}

func TestGenerateMarkdownOutput(t *testing.T) {
	// Load test data from transcript.json
	data, err := os.ReadFile("testdata/transcript.json")
	if err != nil {
		t.Fatalf("Failed to read test data: %v", err)
	}

	// Parse the transcript JSON
	var transcript Transcript
	err = json.Unmarshal(data, &transcript)
	if err != nil {
		t.Fatalf("Failed to parse transcript JSON: %v", err)
	}

	// Create a test video with the transcript data
	video := &Video{
		Metadata: &VideoMetadata{
			VideoId:          "dvft0Gp9sEE",
			Title:            "How I Analyzed 10,000 Sales Calls with AI",
			Author:           "Test Channel",
			ShortDescription: "0:00 Introduction\n3:00 Problem Statement\n6:00 Solution Overview\n9:00 Results",
			ViewCount:        "100000",
			LengthSeconds:    "600", // 10 minutes
		},
		Transcript: &transcript,
	}

	// Generate markdown using Video.Markdown() method
	markdown := video.Markdown()

	// Print first 1000 characters for inspection
	t.Logf("Generated markdown (first 1000 chars):\n%s", markdown[:min(1000, len(markdown))])

	// Print total length
	t.Logf("Total markdown length: %d characters", len(markdown))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
