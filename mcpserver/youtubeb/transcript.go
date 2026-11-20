package youtube

import (
	"fmt"
	"html"
	"log/slog"
	"strconv"
	"strings"
	"time"
)

type Transcript struct {
	ResponseContext struct {
		ServiceTrackingParams []struct {
			Service string `json:"service"`
			Params  []struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			} `json:"params"`
		} `json:"serviceTrackingParams"`
		MainAppWebResponseContext struct {
			DatasyncID    string `json:"datasyncId"`
			LoggedOut     bool   `json:"loggedOut"`
			TrackingParam string `json:"trackingParam"`
		} `json:"mainAppWebResponseContext"`
		WebResponseContextExtensionData struct {
			HasDecorated bool `json:"hasDecorated"`
		} `json:"webResponseContextExtensionData"`
	} `json:"responseContext"`
	Actions []struct {
		ClickTrackingParams         string `json:"clickTrackingParams"`
		UpdateEngagementPanelAction struct {
			TargetID string `json:"targetId"`
			Content  struct {
				TranscriptRenderer struct {
					TrackingParams string `json:"trackingParams"`
					Content        struct {
						TranscriptSearchPanelRenderer struct {
							Body struct {
								TranscriptSegmentListRenderer struct {
									InitialSegments []struct {
										TranscriptSegmentRenderer struct {
											StartMs string `json:"startMs"`
											EndMs   string `json:"endMs"`
											Snippet struct {
												Runs []struct {
													Text string `json:"text"`
												} `json:"runs"`
											} `json:"snippet"`
											StartTimeText struct {
												SimpleText string `json:"simpleText"`
											} `json:"startTimeText"`
											TrackingParams string `json:"trackingParams"`
											Accessibility  struct {
												AccessibilityData struct {
													Label string `json:"label"`
												} `json:"accessibilityData"`
											} `json:"accessibility"`
											TargetID string `json:"targetId"`
										} `json:"transcriptSegmentRenderer"`
									} `json:"initialSegments"`
									NoResultLabel struct {
										Runs []struct {
											Text string `json:"text"`
										} `json:"runs"`
									} `json:"noResultLabel"`
									RetryLabel struct {
										Runs []struct {
											Text string `json:"text"`
										} `json:"runs"`
									} `json:"retryLabel"`
									TouchCaptionsEnabled bool `json:"touchCaptionsEnabled"`
								} `json:"transcriptSegmentListRenderer"`
							} `json:"body"`
							Footer struct {
								TranscriptFooterRenderer struct {
									LanguageMenu struct {
										SortFilterSubMenuRenderer struct {
											SubMenuItems []struct {
												Title        string `json:"title"`
												Selected     bool   `json:"selected"`
												Continuation struct {
													ReloadContinuationData struct {
														Continuation        string `json:"continuation"`
														ClickTrackingParams string `json:"clickTrackingParams"`
													} `json:"reloadContinuationData"`
												} `json:"continuation"`
												TrackingParams string `json:"trackingParams"`
											} `json:"subMenuItems"`
											TrackingParams string `json:"trackingParams"`
										} `json:"sortFilterSubMenuRenderer"`
									} `json:"languageMenu"`
								} `json:"transcriptFooterRenderer"`
							} `json:"footer"`
							TrackingParams string `json:"trackingParams"`
							TargetID       string `json:"targetId"`
						} `json:"transcriptSearchPanelRenderer"`
					} `json:"content"`
				} `json:"transcriptRenderer"`
			} `json:"content"`
		} `json:"updateEngagementPanelAction"`
	} `json:"actions"`
	TrackingParams string `json:"trackingParams"`
}

// Parse chapters from description
type Chapter struct {
	title string
	start time.Duration
}

func (t *Transcript) TranscriptChunks() []TranscriptTextChunk {
	var chunks []TranscriptTextChunk

	// Navigate through the YouTube API response structure
	for _, action := range t.Actions {
		updateAction := action.UpdateEngagementPanelAction
		transcriptRenderer := updateAction.Content.TranscriptRenderer
		searchPanelRenderer := transcriptRenderer.Content.TranscriptSearchPanelRenderer
		segmentListRenderer := searchPanelRenderer.Body.TranscriptSegmentListRenderer

		for _, segment := range segmentListRenderer.InitialSegments {
			segmentRenderer := segment.TranscriptSegmentRenderer

			// Parse start and end times (in milliseconds)
			startMs, err := strconv.ParseFloat(segmentRenderer.StartMs, 64)
			if err != nil {
				continue
			}

			endMs, err := strconv.ParseFloat(segmentRenderer.EndMs, 64)
			if err != nil {
				continue
			}

			// Extract text from runs
			var textParts []string
			for _, run := range segmentRenderer.Snippet.Runs {
				if run.Text != "" {
					textParts = append(textParts, run.Text)
				}
			}
			text := strings.Join(textParts, "")

			if text == "" {
				continue
			}

			// Create transcript chunk
			chunk := TranscriptTextChunk{
				Start: time.Duration(startMs) * time.Millisecond,
				End:   time.Duration(endMs) * time.Millisecond,
				Text:  html.UnescapeString(text),
			}

			chunks = append(chunks, chunk)
		}
	}

	slog.Debug("Successfully parsed transcript", "totalChunks", len(chunks))
	return chunks
}

// GenerateMarkdown creates a markdown representation with chapters and transcripts.
func (t *Transcript) GenerateMarkdown(chapters []Chapter) string {
	var result strings.Builder

	transcriptChunks := t.TranscriptChunks()

	// If no chapters found, create a single "Transcript" section
	if len(chapters) == 0 {
		if len(transcriptChunks) > 0 {
			chapters = append(chapters, Chapter{
				start: 0,
				title: "Transcript",
			})
		}
	}

	// Generate markdown for each chapter
	for i, ch := range chapters {
		if len(chapters) == 1 && ch.title == "Transcript" {
			// For single transcript section, don't show numbering or timing
			result.WriteString(fmt.Sprintf("## %s\n\n", ch.title))
		} else {
			// For multiple chapters, show numbering and timing
			result.WriteString(fmt.Sprintf("## (%d/%d) %s (%s)\n\n", i+1, len(chapters), ch.title, formatDuration(ch.start)))
		}

		startTime := ch.start

		// Default end time - use the last transcript chunk's end time or a large duration
		var endTime time.Duration = 24 * time.Hour // Default large duration
		if len(transcriptChunks) > 0 {
			endTime = transcriptChunks[len(transcriptChunks)-1].End
		}

		// Find the next chapter's start time to use as end time
		if i < len(chapters)-1 {
			endTime = chapters[i+1].start
		}

		// Collect all transcript chunks for this chapter
		var chunkCount int
		for _, chunk := range transcriptChunks {
			// Include chunks that start within this chapter's time range
			if chunk.Start >= startTime && chunk.Start < endTime {
				result.WriteString(chunk.Text + "\n")
				chunkCount++
			}
		}

		// If no chunks were found, try a more lenient approach
		if chunkCount == 0 {
			// Try with a larger tolerance to account for timing differences
			const tolerance = 30 * time.Second
			for _, chunk := range transcriptChunks {
				if chunk.Start >= startTime-tolerance && chunk.Start < endTime+tolerance {
					result.WriteString(chunk.Text + " ")
					chunkCount++
				}
			}

			// If still no chunks found, use nearest chunks
			if chunkCount == 0 {
				// Find the closest chunks
				var closestChunks []TranscriptTextChunk
				var minDistance time.Duration = 24 * time.Hour // Large initial value

				for _, chunk := range transcriptChunks {
					distance := chunk.Start - startTime
					if distance < 0 {
						distance = -distance
					}

					if distance < minDistance {
						minDistance = distance
						closestChunks = []TranscriptTextChunk{chunk}
					} else if distance == minDistance {
						closestChunks = append(closestChunks, chunk)
					}
				}

				// Use the closest chunks
				for _, chunk := range closestChunks {
					result.WriteString(chunk.Text + " ")
					chunkCount++
				}
			}
		}

		result.WriteString("\n\n")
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

// formatDuration formats a duration as HH:MM:SS.
func formatDuration(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d:%02d",
		int(d.Hours()), int(d.Minutes())%60, int(d.Seconds())%60)
}
