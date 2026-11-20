package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/joho/godotenv/autoload"
)

const supadataEndpoint = "https://api.supadata.ai/v1/transcript"

type transcriptResponse struct {
	Lang    string          `json:"lang"`
	Content []transcriptRow `json:"content"`
}

type transcriptRow struct {
	Text     string `json:"text"`
	Offset   int64  `json:"offset"`
	Duration int64  `json:"duration"`
	Lang     string `json:"lang"`
}

func main() {
	videoURL, outputDir := parseArgs()

	videoID, err := getVideoID(videoURL)
	if err != nil {
		exitf("invalid YouTube URL: %v", err)
	}

	apiKey := strings.TrimSpace(os.Getenv("SUPADATA_API_KEY"))
	if apiKey == "" {
		exitf("api key error: set SUPADATA_API_KEY")
	}

	resp, err := fetchTranscript(videoURL, apiKey)
	if err != nil {
		exitf("failed to fetch transcript: %v", err)
	}
	if len(resp.Content) == 0 {
		exitf("transcript is empty")
	}

	body := buildTranscriptText(resp.Content)
	outPath := filepath.Join(outputDir, videoID+".txt")

	if err := os.WriteFile(outPath, []byte(body), 0o644); err != nil {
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
		exitf("usage: go run sudadata/main.go <youtube_url> [-o <dir>]")
	}

	return videoURL, outDir
}

func fetchTranscript(videoURL, apiKey string) (*transcriptResponse, error) {
	u, err := url.Parse(supadataEndpoint)
	if err != nil {
		return nil, err
	}

	q := u.Query()
	q.Set("url", videoURL)
	u.RawQuery = q.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-api-key", apiKey)

	client := &http.Client{Timeout: 20 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("supadata returned status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}

	var tr transcriptResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, fmt.Errorf("invalid json response: %w", err)
	}

	return &tr, nil
}

func buildTranscriptText(content []transcriptRow) string {
	lines := make([]string, 0, len(content))
	for _, row := range content {
		text := strings.TrimSpace(row.Text)
		if text == "" {
			continue
		}
		lines = append(lines, text)
	}
	return strings.Join(lines, "\n") + "\n"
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

	return "", errors.New("video ID not found")
}

func exitf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
