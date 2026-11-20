// /Users/Shared/Workspace/github.com/masacento/youtubesum/local/main.go
package main

import (
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/horiagug/youtube-transcript-api-go/pkg/yt_transcript"
	ytfmt "github.com/horiagug/youtube-transcript-api-go/pkg/yt_transcript_formatters"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	videoURL, outputDir := parseArgs()

	videoID, err := getVideoID(videoURL)
	if err != nil {
		exitf("invalid YouTube URL: %v", err)
	}

	transcript, err := getYoutubeTranscript(videoID)
	if err != nil {
		exitf("failed to fetch transcript: %v", err)
	}
	if len(transcript) == 0 {
		exitf("transcript is empty")
	}

	outPath := filepath.Join(outputDir, videoID+".txt")

	if err := os.WriteFile(outPath, []byte(transcript), 0o644); err != nil {
		exitf("failed to save %s: %v", outPath, err)
	}

	fmt.Printf("saved: %s\n", outPath)
}

func parseArgs() (string, string) {
	defaultOutputDir, err := os.Getwd()
	if err != nil {
		defaultOutputDir = "."
	}

	outDir := defaultOutputDir
	flag.StringVar(&outDir, "o", defaultOutputDir, "output directory")
	flag.Parse()

	videoURL := ""
	if flag.NArg() > 0 {
		videoURL = strings.TrimSpace(flag.Arg(0))
	}
	if videoURL == "" {
		exitf("usage: go run local/main.go <youtube_url> [-o <dir>]")
	}

	return videoURL, outDir
}

func getYoutubeTranscript(videoID string) (string, error) {
	client := yt_transcript.NewClient(
		yt_transcript.WithFormatter(ytfmt.NewTextFormatter(ytfmt.WithTimestamps(false))),
	)

	languages := []string{"en"}
	transcript, err := client.GetFormattedTranscripts(videoID, languages, true)
	if err != nil {
		return "", fmt.Errorf("getting youtube transcript: %w", err)
	}

	return transcript, nil
}

func getVideoID(urlstr string) (string, error) {
	u, err := url.Parse(urlstr)
	if err != nil {
		return "", err
	}

	if u.Host == "youtu.be" {
		return strings.TrimPrefix(u.Path, "/"), nil
	}

	if strings.Contains(u.Host, "youtube.com") {
		query := u.Query()
		if videoID := query.Get("v"); videoID != "" {
			return videoID, nil
		}

		if strings.HasPrefix(u.Path, "/embed/") {
			return strings.TrimPrefix(u.Path, "/embed/"), nil
		}

		if strings.HasPrefix(u.Path, "/v/") {
			return strings.TrimPrefix(u.Path, "/v/"), nil
		}
	}

	return "", fmt.Errorf("video ID not found")
}

func exitf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
