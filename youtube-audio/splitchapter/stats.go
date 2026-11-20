package main

import "time"

// CalculateSpeakerStats calculates statistics for each speaker
func CalculateSpeakerStats(entries []Entry) map[string]SpeakerStats {
	stats := make(map[string]SpeakerStats)
	
	for _, entry := range entries {
		s := stats[entry.Speaker]
		s.Speaker = entry.Speaker
		s.TotalEntries++
		s.TotalWords += entry.WordCount
		s.TotalChars += entry.CharCount
		
		// Estimate speaking time (rough estimate: 150 words per minute)
		estimatedTime := time.Duration(float64(entry.WordCount) / 150.0 * float64(time.Minute))
		s.TotalTime += estimatedTime
		
		stats[entry.Speaker] = s
	}
	
	return stats
}

// CalculateChapterStats calculates statistics for a chapter
func CalculateChapterStats(chapter Chapter) Chapter {
	chapter.WordCount = 0
	chapter.CharCount = 0
	
	for _, entry := range chapter.Entries {
		chapter.WordCount += entry.WordCount
		chapter.CharCount += entry.CharCount
	}
	
	if len(chapter.Entries) > 0 {
		chapter.Duration = chapter.EndTime - chapter.StartTime
	}
	
	return chapter
}

