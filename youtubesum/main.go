package main

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/masacento/youtubesum/baml_client"
	"github.com/masacento/youtubesum/baml_client/types"
	"github.com/masacento/youtubesum/chunking"

	_ "github.com/joho/godotenv/autoload"
)

func main() {
	transcriptBin := flag.String("transcript-bin", "./getsupadata", "transcript fetcher binary path")
	transcriptDir := flag.String("transcript-dir", "./transcripts", "directory where <videoID>.txt is cached")
	flag.Parse()

	if flag.NArg() <= 0 {
		fmt.Println("Usage: youtubesum [flags] <videoID or YouTube URL>")
		os.Exit(1)
	}

	var err error
	input := flag.Arg(0)
	videoID := input
	videoURL := input
	if strings.HasPrefix(input, "http") {
		videoID, err = getVideoID(input)
		if err != nil {
			fmt.Printf("Error parsing YouTube URL: %v\n", err)
			os.Exit(1)
		}
	} else {
		videoURL = "https://www.youtube.com/watch?v=" + videoID
	}
	fmt.Println("YouTube Video ID:", videoID)

	transcript, err := getOrFetchTranscript(videoID, videoURL, *transcriptBin, *transcriptDir)
	if err != nil {
		fmt.Printf("Error getting YouTube transcript: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Got YouTube transcript:", len(transcript))
	if len(transcript) < 1000 {
		fmt.Println("No transcript found")
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	prefix := fmt.Sprintf("youtube/%s", time.Now().Format("2006/1/2"))
	err = UploadBlob(ctx, fmt.Sprintf("%s/%s.txt", prefix, videoID), []byte(transcript))
	if err != nil {
		fmt.Printf("Error uploading transcript: %v\n", err)
	}
	fmt.Println("Uploaded transcript:", prefix+"/"+videoID+".txt")

	md, err := summarizeTranscript(ctx, videoID, transcript, 8000)
	if err != nil {
		fmt.Printf("Error summarizing transcript: %v\n", err)
		os.Exit(1)
	}

	err = UploadBlob(ctx, fmt.Sprintf("%s/%s.md", prefix, videoID), []byte(md))
	if err != nil {
		fmt.Printf("Error uploading transcript: %v\n", err)
	}
	fmt.Println("Uploaded transcript summary:", prefix+"/"+videoID+".md")

	fmt.Println(md)
}

func summarizeTranscript(ctx context.Context, videoID, transcript string, splitTokens int) (string, error) {
	chunks := chunking.Split(string(transcript), splitTokens)
	all := []types.QuestionAnswer{}
	for _, c := range chunks {
		qa, err := baml_client.SummarizeJoin(ctx, string(c), getQuestions(all))
		if err != nil {
			return "", fmt.Errorf("summarizing chunk: %w", err)
		}
		fmt.Println(qa)
		all = append(all, qa...)
		fmt.Println(len(qa))
	}

	sm := chunking.Split(string(transcript), 2000)
	bg, err := baml_client.ExtractBackground(context.Background(), sm[0], getQuestions(all))
	if err != nil {
		return "", fmt.Errorf("extracting background: %w", err)
	}

	md := strings.Builder{}

	md.WriteString("# " + bg.Title)
	md.WriteString("\n\n")
	md.WriteString("URL: https://www.youtube.com/watch?v=" + videoID)
	md.WriteString("\n\n")
	md.WriteString("Background: " + bg.Background)
	md.WriteString("\n\n")

	for _, c := range all {
		md.WriteString("## " + c.Questions)
		md.WriteString("\n\n")
		md.WriteString(c.Answers)
		md.WriteString("\n\n\n")
	}

	return md.String(), nil
}

func getQuestions(all []types.QuestionAnswer) []string {
	questions := make([]string, len(all))
	for i, qa := range all {
		questions[i] = qa.Questions
	}
	return questions
}

func getOrFetchTranscript(videoID, videoURL, transcriptBin, transcriptDir string) (string, error) {
	path := filepath.Join(transcriptDir, videoID+".txt")

	if b, err := os.ReadFile(path); err == nil {
		fmt.Printf("Transcript source: cache (%s)\n", path)
		return string(b), nil
	}

	fmt.Printf("Transcript source: fetch via binary (%s)\n", transcriptBin)
	if err := os.MkdirAll(transcriptDir, 0o755); err != nil {
		return "", fmt.Errorf("creating transcript dir: %w", err)
	}

	cmd := exec.Command(transcriptBin, "-o", transcriptDir, videoURL)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("running %s failed: %w: %s", transcriptBin, err, strings.TrimSpace(string(out)))
	}

	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("transcript not found after fetch: %w", err)
	}

	return string(b), nil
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
