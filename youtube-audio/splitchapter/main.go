package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"
)

func main() {
	var (
		inputFile  = flag.String("input", "transcript.txt", "Input transcript file")
		outputFile = flag.String("output", "chapters.json", "Output chapters file")
		outputDir  = flag.String("output-dir", ".", "Output directory for chapter text files")
		minDur     = flag.Duration("min-duration", 2*time.Minute, "Minimum chapter duration")
		minWords   = flag.Int("min-words", 50, "Minimum words per chapter")
		speakerGap = flag.Duration("speaker-gap", 30*time.Second, "Gap threshold for speaker switch")
		timeGap    = flag.Duration("time-gap", 1*time.Minute, "Time gap threshold for splitting")
		minEntries = flag.Int("min-entries", 3, "Minimum entries per chapter")
	)
	flag.Parse()

	// Parse transcript
	fmt.Printf("Parsing transcript from %s...\n", *inputFile)
	entries, err := ParseTranscript(*inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing transcript: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Parsed %d entries\n", len(entries))

	// Calculate speaker statistics
	stats := CalculateSpeakerStats(entries)
	fmt.Println("\nSpeaker Statistics:")
	for _, s := range stats {
		fmt.Printf("  Speaker %s: %d entries, %d words, ~%s\n",
			s.Speaker, s.TotalEntries, s.TotalWords, s.TotalTime.Round(time.Second))
	}

	// Configure chapter splitting
	config := Config{
		MinChapterDuration:   *minDur,
		MinChapterWords:      *minWords,
		SpeakerSwitchGap:     *speakerGap,
		TimeGapThreshold:     *timeGap,
		MinEntriesPerChapter: *minEntries,
	}

	// Split into chapters
	fmt.Printf("\nSplitting into chapters...\n")
	chapters := SplitIntoChapters(entries, config)
	fmt.Printf("Created %d chapters\n", len(chapters))

	// Display chapters summary
	fmt.Println("\nChapter Summary:")
	for _, ch := range chapters {
		fmt.Printf("  Chapter %d: %s - %s (Speaker %s, %d entries, %d words, %s)\n",
			ch.ID,
			formatDuration(ch.StartTime),
			formatDuration(ch.EndTime),
			ch.MainSpeaker,
			len(ch.Entries),
			ch.WordCount,
			ch.Duration.Round(time.Second))
	}

	// Save to JSON
	fmt.Printf("\nSaving chapters to %s...\n", *outputFile)
	output, err := json.MarshalIndent(chapters, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error marshaling JSON: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(*outputFile, output, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing file: %v\n", err)
		os.Exit(1)
	}

	// Write chapter text files
	fmt.Printf("\nWriting chapter text files to %s...\n", *outputDir)
	if err := WriteChapterTextFiles(chapters, *outputDir); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing chapter text files: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Wrote %d chapter text files\n", len(chapters))

	fmt.Println("Done!")
}

func formatDuration(d time.Duration) string {
	totalSeconds := int(d.Seconds())
	hours := totalSeconds / 3600
	minutes := (totalSeconds % 3600) / 60
	seconds := totalSeconds % 60

	if hours > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}
