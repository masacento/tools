package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net/url"
	"os"
	"time"

	youtube "github.com/masacento/mcp-server/youtubeb"
)

// extractVideoID extracts the video ID from a YouTube URL.
// It supports both youtube.com and youtu.be formats.
func extractVideoID(youtubeURL string) (string, error) {
	u, err := url.Parse(youtubeURL)
	if err != nil {
		return "", fmt.Errorf("failed to parse URL: %w", err)
	}

	// Handle youtu.be format
	if u.Host == "youtu.be" {
		// Remove leading slash from path
		if len(u.Path) > 1 {
			return u.Path[1:], nil
		}
		return "", fmt.Errorf("invalid youtu.be URL format")
	}

	// Handle youtube.com format
	if u.Host == "www.youtube.com" || u.Host == "youtube.com" {
		query := u.Query()
		videoID := query.Get("v")
		if videoID == "" {
			return "", fmt.Errorf("video ID not found in URL")
		}
		return videoID, nil
	}

	return "", fmt.Errorf("unsupported URL format")
}

func main() {

	// Check command line arguments
	if len(os.Args) < 2 {
		fmt.Println("Usage: program <youtube_url>")
		fmt.Println("Example: program 'https://www.youtube.com/watch?v=d-diB65scQU'")
		os.Exit(1)
	}

	youtubeURL := os.Args[1]
	// Extract video ID from URL
	videoID, err := extractVideoID(youtubeURL)
	if err != nil {
		slog.Error("Failed to extract video ID from URL", "error", err, "url", youtubeURL)
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	video, err := youtube.GetVideoWithTranscript(ctx, videoID)
	if err != nil {
		log.Fatal(err)
	}
	videoMarkdown := video.Markdown()
	fmt.Println(videoMarkdown)
}
