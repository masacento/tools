package main

import "time"

// Entry represents a single transcript entry
type Entry struct {
	Speaker     string
	Timestamp   time.Duration // Time in seconds from start
	Text        string
	WordCount   int
	CharCount   int
}

// Chapter represents a chapter segment
type Chapter struct {
	ID          int
	StartTime   time.Duration
	EndTime     time.Duration
	MainSpeaker string
	Entries     []Entry
	Duration    time.Duration
	WordCount   int
	CharCount   int
}

// SpeakerStats contains statistics for a speaker
type SpeakerStats struct {
	Speaker      string
	TotalEntries int
	TotalTime    time.Duration
	TotalWords   int
	TotalChars   int
}

// Config holds configuration parameters for chapter splitting
type Config struct {
	MinChapterDuration    time.Duration // Minimum chapter length
	MinChapterWords       int           // Minimum words per chapter
	SpeakerSwitchGap      time.Duration // Gap threshold for speaker switch
	TimeGapThreshold      time.Duration // Time gap threshold for splitting
	MinEntriesPerChapter  int           // Minimum entries per chapter
}

// DefaultConfig returns default configuration
func DefaultConfig() Config {
	return Config{
		MinChapterDuration:   2 * time.Minute,  // 2 minutes minimum
		MinChapterWords:      50,                // 50 words minimum
		SpeakerSwitchGap:     30 * time.Second, // 30 seconds gap for speaker switch
		TimeGapThreshold:     1 * time.Minute,  // 1 minute gap threshold
		MinEntriesPerChapter: 3,                // At least 3 entries
	}
}

