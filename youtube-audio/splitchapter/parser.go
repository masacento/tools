package main

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	speakerRegex = regexp.MustCompile(`^Speaker (\d+):\s*$`)
	timeRegexMMSS = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
	timeRegexHHMMSS = regexp.MustCompile(`^(\d{1,2}):(\d{2}):(\d{2})$`)
)

// ParseTranscript parses a transcript file and returns a slice of entries
func ParseTranscript(filename string) ([]Entry, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	var entries []Entry
	scanner := bufio.NewScanner(file)
	
	var currentSpeaker string
	var currentTimestamp time.Duration
	var currentText strings.Builder
	
	lineNum := 0
	
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		
		// Skip empty lines
		if line == "" {
			// If we have accumulated text, save the entry
			if currentText.Len() > 0 && currentSpeaker != "" {
				text := currentText.String()
				entries = append(entries, Entry{
					Speaker:   currentSpeaker,
					Timestamp: currentTimestamp,
					Text:      text,
					WordCount: len(strings.Fields(text)),
					CharCount: len(text),
				})
				currentText.Reset()
			}
			continue
		}
		
		// Check if it's a speaker line
		if matches := speakerRegex.FindStringSubmatch(line); matches != nil {
			// Save previous entry if exists
			if currentText.Len() > 0 && currentSpeaker != "" {
				text := currentText.String()
				entries = append(entries, Entry{
					Speaker:   currentSpeaker,
					Timestamp: currentTimestamp,
					Text:      text,
					WordCount: len(strings.Fields(text)),
					CharCount: len(text),
				})
				currentText.Reset()
			}
			currentSpeaker = matches[1]
			continue
		}
		
		// Check if it's a timestamp line (MM:SS or HH:MM:SS)
		if matches := timeRegexHHMMSS.FindStringSubmatch(line); matches != nil {
			hours, _ := strconv.Atoi(matches[1])
			minutes, _ := strconv.Atoi(matches[2])
			seconds, _ := strconv.Atoi(matches[3])
			currentTimestamp = time.Duration(hours)*time.Hour + 
				time.Duration(minutes)*time.Minute + 
				time.Duration(seconds)*time.Second
			continue
		}
		
		if matches := timeRegexMMSS.FindStringSubmatch(line); matches != nil {
			minutes, _ := strconv.Atoi(matches[1])
			seconds, _ := strconv.Atoi(matches[2])
			currentTimestamp = time.Duration(minutes)*time.Minute + 
				time.Duration(seconds)*time.Second
			continue
		}
		
		// Otherwise, it's text content
		if currentSpeaker != "" {
			if currentText.Len() > 0 {
				currentText.WriteString(" ")
			}
			currentText.WriteString(line)
		}
	}
	
	// Save the last entry
	if currentText.Len() > 0 && currentSpeaker != "" {
		text := currentText.String()
		entries = append(entries, Entry{
			Speaker:   currentSpeaker,
			Timestamp: currentTimestamp,
			Text:      text,
			WordCount: len(strings.Fields(text)),
			CharCount: len(text),
		})
	}
	
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading file: %w", err)
	}
	
	return entries, nil
}

