package youtube

import (
	"fmt"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/hum/vcat"
)

// Video represents a YouTube video with transcript.
type Video struct {
	Title         string
	URL           string
	Description   string
	LengthSeconds int
	Transcript    []vcat.TranscriptTextChunk
}

// Chapter represents a chapter of a video.
type Chapter struct {
	Title string
	Start time.Duration
}

// GetVideo gets a YouTube video from the given URL.
func GetVideo(url string) (Video, error) {

	v, err := vcat.GetVideo(url)
	if err != nil {
		log.Printf("error: %v", err)
		return Video{}, err
	}
	length, _ := strconv.Atoi(v.Metadata.LengthSeconds)
	log.Printf("length: %d, transcript: %v", length, v.Transcript)
	video := Video{
		Title:         v.Metadata.Title,
		URL:           url,
		LengthSeconds: length,
		Description:   v.Metadata.ShortDescription,
		Transcript:    v.Transcript,
	}
	return video, nil
}

// Chapters returns all chapters of the video.
func (v *Video) Chapters() []Chapter {
	var chapters []Chapter
	lines := strings.Split(v.Description, "\n")
	for _, line := range lines {
		// HH:MM:SS形式（00:00:00）
		if match := regexp.MustCompile(`(\d{2}:\d{2}:\d{2})\s+(.+)`).FindStringSubmatch(line); match != nil {
			chapters = append(chapters, Chapter{
				Start: parseTime(match[1]),
				Title: match[2],
			})
			// H:MM:SS形式（0:00:00）
		} else if match := regexp.MustCompile(`(\d{1}:\d{2}:\d{2})\s+(.+)`).FindStringSubmatch(line); match != nil {
			// 先頭に0を追加して標準形式に変換
			timeStr := "0" + match[1]
			chapters = append(chapters, Chapter{
				Start: parseTime(timeStr),
				Title: match[2],
			})
			// MM:SS形式（00:00）
		} else if match := regexp.MustCompile(`(\d{1,2}:\d{2})\s+(.+)`).FindStringSubmatch(line); match != nil {
			parts := strings.Split(match[1], ":")
			minutes, _ := strconv.Atoi(parts[0])
			seconds, _ := strconv.Atoi(parts[1])
			duration := time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
			chapters = append(chapters, Chapter{
				Start: duration,
				Title: match[2],
			})
		}
	}

	// If no TOC is found, split the transcript into chapters at each 10 minutes.
	if len(chapters) == 0 {
		chapters = splitChaptersByTime(v.Transcript, 10*time.Minute)
	}
	return chapters
}

// ChapterTranscripts returns the transcripts of the video as a string.
func (v *Video) ChapterTranscripts() string {
	var result strings.Builder
	chapters := v.Chapters()
	log.Printf("Chapters: %v", chapters)
	for i, chapter := range chapters {
		result.WriteString(v.ChapterTranscript(chapter, fmt.Sprintf("(%d/%d) ", i+1, len(chapters))))
		result.WriteString("\n\n\n")
	}
	return result.String()
}

// ChapterTranscript returns the transcripts given a chapter. Given prefix parameter is used for the chapter title.
func (v *Video) ChapterTranscript(chapter Chapter, prefix string) string {
	var result strings.Builder
	result.WriteString(fmt.Sprintf("## %s%s (%s)\n\n", prefix, chapter.Title, formatDuration(chapter.Start)))

	startTime := chapter.Start

	// Default end time is the video length
	endTime := time.Duration(v.LengthSeconds) * time.Second

	// Find the next chapter's start time to use as end time
	chapters := v.Chapters()
	for i, c := range chapters {
		if c.Start == chapter.Start && i < len(chapters)-1 {
			endTime = chapters[i+1].Start
			break
		}
	}

	// Collect all transcript chunks for this chapter
	var chunkCount int
	for _, chunk := range v.Transcript {
		chunkStartTime := parseTime(chunk.Start)

		// Include chunks that start within this chapter's time range
		if chunkStartTime >= startTime && chunkStartTime < endTime {
			result.WriteString(chunk.Text + " ")
			chunkCount++
		}
	}

	// If no chunks were found, try a more lenient approach
	if chunkCount == 0 {
		fmt.Printf("Warning: No chunks found for chapter '%s' (%s). Using lenient matching.\n",
			chapter.Title, formatDuration(chapter.Start))

		// Try with a larger tolerance to account for timing differences
		const tolerance = 30 * time.Second
		for _, chunk := range v.Transcript {
			chunkStartTime := parseTime(chunk.Start)

			if chunkStartTime >= startTime-tolerance && chunkStartTime < endTime+tolerance {
				result.WriteString(chunk.Text + " ")
				chunkCount++
			}
		}

		// もし依然としてチャンクが見つからない場合は、最も近いチャンクを使用
		if chunkCount == 0 {
			fmt.Printf("Warning: Still no chunks found for chapter '%s' (%s). Using nearest chunks.\n",
				chapter.Title, formatDuration(chapter.Start))

			// 最も近いチャンクを見つける
			var closestChunks []vcat.TranscriptTextChunk
			var minDistance time.Duration = 24 * time.Hour // 大きな初期値

			for _, chunk := range v.Transcript {
				chunkStartTime := parseTime(chunk.Start)
				distance := chunkStartTime - startTime
				if distance < 0 {
					distance = -distance
				}

				if distance < minDistance {
					minDistance = distance
					closestChunks = []vcat.TranscriptTextChunk{chunk}
				} else if distance == minDistance {
					closestChunks = append(closestChunks, chunk)
				}
			}

			// 最も近いチャンクを使用
			for _, chunk := range closestChunks {
				result.WriteString(chunk.Text + " ")
				chunkCount++
			}
		}
	}
	return result.String()
}

// parseTime parses a time string into a time.Duration.
func parseTime(timestr string) time.Duration {
	// 先頭の空白を削除
	timestr = strings.TrimSpace(timestr)

	timeParts := strings.Split(timestr, ":")

	// Ensure we have 3 parts (HH:MM:SS)
	if len(timeParts) != 3 {
		// If we only have MM:SS, add a 0 for hours
		if len(timeParts) == 2 {
			timeParts = append([]string{"00"}, timeParts...)
		} else {
			// Invalid format, return 0
			return 0
		}
	}

	// Parse each component with proper error handling
	hours, err := strconv.Atoi(timeParts[0])
	if err != nil {
		hours = 0
	}

	minutes, err := strconv.Atoi(timeParts[1])
	if err != nil {
		minutes = 0
	}

	seconds, err := strconv.Atoi(timeParts[2])
	if err != nil {
		seconds = 0
	}

	return time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
}

// splitChaptersByTime splits the transcript into chapters at each duration interval.
func splitChaptersByTime(transcript []vcat.TranscriptTextChunk, duration time.Duration) []Chapter {
	var chapters []Chapter
	var lastChapterTime time.Duration

	// Add first chapter at 00:00:00
	if len(transcript) > 0 {
		chapters = append(chapters, Chapter{
			Start: 0,
			Title: "Chunk 1",
		})
		lastChapterTime = 0
	}

	// Add chapters at each duration interval
	for _, chunk := range transcript {
		chunkTime := parseTime(chunk.Start)
		if chunkTime >= lastChapterTime+duration {
			chapters = append(chapters, Chapter{
				Start: chunkTime,
				Title: fmt.Sprintf("Chunk %d", len(chapters)+1),
			})
			lastChapterTime = chunkTime
		}
	}

	return chapters
}

// SaveChapterTranscriptsToFiles saves each chapter transcript to a separate file in the specified directory.
// Files will be named as chapter1.txt, chapter2.txt, etc.
func (v *Video) SaveChapterTranscriptsToFiles(directory string) error {
	chapters := v.Chapters()
	for i, chapter := range chapters {
		filename := fmt.Sprintf("%s/chapter%d.txt", directory, i+1)
		content := v.ChapterTranscript(chapter, fmt.Sprintf("(%d/%d) ", i+1, len(chapters)))

		// Create the file
		err := os.WriteFile(filename, []byte(content), 0644)
		if err != nil {
			return fmt.Errorf("failed to write chapter %d to file: %w", i+1, err)
		}
	}
	return nil
}

// SaveDebugInfo saves debug information about chapters and transcript chunks to help diagnose issues.
func (v *Video) SaveDebugInfo(filename string) error {
	var debug strings.Builder

	debug.WriteString("# Video Debug Information\n\n")
	debug.WriteString(fmt.Sprintf("Title: %s\n", v.Title))
	debug.WriteString(fmt.Sprintf("URL: %s\n", v.URL))
	debug.WriteString(fmt.Sprintf("Length: %d seconds\n\n", v.LengthSeconds))

	debug.WriteString("## Chapters\n\n")
	chapters := v.Chapters()
	for i, chapter := range chapters {
		endTime := time.Duration(v.LengthSeconds) * time.Second
		if i < len(chapters)-1 {
			endTime = chapters[i+1].Start
		}

		debug.WriteString(fmt.Sprintf("%d. %s (Start: %s, End: %s, Duration: %s)\n",
			i+1, chapter.Title, formatDuration(chapter.Start),
			formatDuration(endTime), formatDuration(endTime-chapter.Start)))
	}

	debug.WriteString("\n## Transcript Chunks Sample\n\n")
	// Print first 10 and last 10 chunks for reference
	maxSample := 10
	if len(v.Transcript) < maxSample*2 {
		maxSample = len(v.Transcript) / 2
	}

	for i := 0; i < maxSample && i < len(v.Transcript); i++ {
		chunk := v.Transcript[i]
		debug.WriteString(fmt.Sprintf("%d. [%s] %s\n",
			i+1, chunk.Start, chunk.Text))
	}

	debug.WriteString("\n...\n\n")

	for i := len(v.Transcript) - maxSample; i < len(v.Transcript); i++ {
		if i < 0 {
			continue
		}
		chunk := v.Transcript[i]
		debug.WriteString(fmt.Sprintf("%d. [%s] %s\n",
			i+1, chunk.Start, chunk.Text))
	}

	return os.WriteFile(filename, []byte(debug.String()), 0644)
}

// formatDuration formats a time.Duration as HH:MM:SS
func formatDuration(d time.Duration) string {
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}
