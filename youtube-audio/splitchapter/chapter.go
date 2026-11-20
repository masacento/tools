package main

// SplitIntoChapters splits entries into chapters based on the configuration
func SplitIntoChapters(entries []Entry, config Config) []Chapter {
	if len(entries) == 0 {
		return nil
	}
	
	var chapters []Chapter
	var currentChapter Chapter
	currentChapter.ID = 1
	currentChapter.StartTime = entries[0].Timestamp
	
	// Determine main speaker for current segment
	speakerCounts := make(map[string]int)
	
	for i, entry := range entries {
		// Check if we should start a new chapter
		shouldSplit := false
		
		// Check time gap
		if i > 0 {
			timeGap := entry.Timestamp - entries[i-1].Timestamp
			if timeGap > config.TimeGapThreshold {
				shouldSplit = true
			}
		}
		
		// Check speaker switch with significant gap
		if i > 0 && entry.Speaker != entries[i-1].Speaker {
			timeGap := entry.Timestamp - entries[i-1].Timestamp
			if timeGap > config.SpeakerSwitchGap {
				shouldSplit = true
			}
		}
		
		// If we should split and current chapter has enough content, finalize it
		if shouldSplit && len(currentChapter.Entries) > 0 {
			// Check if current chapter meets minimum requirements
			if meetsMinimumRequirements(currentChapter, config) {
				currentChapter.EndTime = entries[i-1].Timestamp
				currentChapter = determineMainSpeaker(currentChapter)
				currentChapter = CalculateChapterStats(currentChapter)
				chapters = append(chapters, currentChapter)
			}
			
			// Start new chapter
			currentChapter = Chapter{
				ID:        len(chapters) + 1,
				StartTime: entry.Timestamp,
				Entries:   []Entry{},
			}
			speakerCounts = make(map[string]int)
		}
		
		// Add entry to current chapter
		currentChapter.Entries = append(currentChapter.Entries, entry)
		speakerCounts[entry.Speaker]++
		
		// Check if current chapter meets requirements and should be split
		if len(currentChapter.Entries) >= config.MinEntriesPerChapter {
			chapter := currentChapter
			chapter.EndTime = entry.Timestamp
			chapter = determineMainSpeaker(chapter)
			chapter = CalculateChapterStats(chapter)
			
			if meetsMinimumRequirements(chapter, config) {
				// Check if we should split based on speaker dominance
				if shouldSplitBySpeakerDominance(chapter, config) {
					currentChapter.EndTime = entry.Timestamp
					currentChapter = determineMainSpeaker(currentChapter)
					currentChapter = CalculateChapterStats(currentChapter)
					chapters = append(chapters, currentChapter)
					
					// Start new chapter
					currentChapter = Chapter{
						ID:        len(chapters) + 1,
						StartTime: entry.Timestamp,
						Entries:   []Entry{},
					}
					speakerCounts = make(map[string]int)
				}
			}
		}
	}
	
	// Finalize last chapter
	if len(currentChapter.Entries) > 0 {
		if len(entries) > 0 {
			currentChapter.EndTime = entries[len(entries)-1].Timestamp
		}
		currentChapter = determineMainSpeaker(currentChapter)
		currentChapter = CalculateChapterStats(currentChapter)
		
		// Only add if it meets minimum requirements or merge with previous
		if meetsMinimumRequirements(currentChapter, config) {
			chapters = append(chapters, currentChapter)
		} else if len(chapters) > 0 {
			// Merge with previous chapter
			prevChapter := &chapters[len(chapters)-1]
			prevChapter.Entries = append(prevChapter.Entries, currentChapter.Entries...)
			prevChapter.EndTime = currentChapter.EndTime
			*prevChapter = determineMainSpeaker(*prevChapter)
			*prevChapter = CalculateChapterStats(*prevChapter)
		}
	}
	
	return chapters
}

// determineMainSpeaker determines the main speaker for a chapter
func determineMainSpeaker(chapter Chapter) Chapter {
	if len(chapter.Entries) == 0 {
		return chapter
	}
	
	speakerCounts := make(map[string]int)
	for _, entry := range chapter.Entries {
		speakerCounts[entry.Speaker]++
	}
	
	maxCount := 0
	mainSpeaker := ""
	for speaker, count := range speakerCounts {
		if count > maxCount {
			maxCount = count
			mainSpeaker = speaker
		}
	}
	
	chapter.MainSpeaker = mainSpeaker
	return chapter
}

// meetsMinimumRequirements checks if a chapter meets minimum requirements
func meetsMinimumRequirements(chapter Chapter, config Config) bool {
	if len(chapter.Entries) < config.MinEntriesPerChapter {
		return false
	}
	
	if chapter.Duration < config.MinChapterDuration {
		return false
	}
	
	if chapter.WordCount < config.MinChapterWords {
		return false
	}
	
	return true
}

// shouldSplitBySpeakerDominance checks if we should split based on speaker changes
func shouldSplitBySpeakerDominance(chapter Chapter, config Config) bool {
	if len(chapter.Entries) < 10 {
		return false
	}
	
	// Check if there's a clear speaker dominance change in recent entries
	recentEntries := chapter.Entries
	if len(recentEntries) > 20 {
		recentEntries = recentEntries[len(recentEntries)-20:]
	}
	
	speakerCounts := make(map[string]int)
	for _, entry := range recentEntries {
		speakerCounts[entry.Speaker]++
	}
	
	// If a new speaker has taken over significantly, consider splitting
	// This is a heuristic - if a new speaker has more than 60% of recent entries
	totalRecent := len(recentEntries)
	for _, count := range speakerCounts {
		if float64(count)/float64(totalRecent) > 0.6 {
			// Check if this is different from the main speaker
			recentMainSpeaker := ""
			maxCount := 0
			for speaker, c := range speakerCounts {
				if c > maxCount {
					maxCount = c
					recentMainSpeaker = speaker
				}
			}
			if recentMainSpeaker != chapter.MainSpeaker {
				return true
			}
		}
	}
	
	return false
}

