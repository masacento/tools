package youtube

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

// Video represents the complete video data with metadata and transcript
type Video struct {
	Metadata   *VideoMetadata `json:"metadata"`
	Transcript *Transcript    `json:"transcript"`
}

// VideoMetadata stores information related to the video
type VideoMetadata struct {
	VideoId          string   `json:"videoId"`
	Title            string   `json:"title"`
	LengthSeconds    string   `json:"lengthSeconds"`
	Keywords         []string `json:"keywords"`
	ChannelId        string   `json:"channelId"`
	ShortDescription string   `json:"shortDescription"`
	ViewCount        string   `json:"viewCount"`
	Author           string   `json:"author"`
}

// TranscriptTextChunk represents a single chunk of transcript text with timing
type TranscriptTextChunk struct {
	Start time.Duration `json:"start"` // Start time of the text (HH:MM:SS format)
	End   time.Duration `json:"end"`   // End time of the text (HH:MM:SS format)
	Text  string        `json:"text"`  // The text being said
}

// GetVideoWithTranscript retrieves video metadata and transcript by video ID
func GetVideoWithTranscript(ctx context.Context, videoID string) (*Video, error) {
	slog.Debug("Starting GetVideoWithTranscript", "videoID", videoID)

	// chromews := os.Getenv("CHROME_WS")
	// Initialize browser
	slog.Debug("Looking for browser path")
	path, _ := launcher.LookPath()
	slog.Debug("Found browser path", "path", path)

	var browser *rod.Browser
	var page *rod.Page
	var err error
	chromews := os.Getenv("CHROME_WS")
	if chromews != "" {
		slog.Info("Launching browser", "chromews", chromews)
		browser = rod.New().ControlURL(chromews).MustConnect()
		pages := browser.MustPages()
		page = pages.MustFindByURL("youtube\\.com")
		page.MustWaitLoad()
	} else {
		slog.Debug("Launching browser with headless mode")
		u, err := launcher.New().
			Bin(path).
			Set("no-sandbox").
			Set("disable-gpu").
			Headless(false).
			// Set("disable-dev-shm-usage").
			// Set("autoplay-policy", "user-gesture-required").
			Set("mute-audio").
			Launch()
		if err != nil {
			slog.Error("Failed to launch browser", "error", err)
			return nil, fmt.Errorf("failed to launch browser: %w", err)
		}
		slog.Debug("Connecting to browser")
		browser := rod.New().ControlURL(u).Context(ctx).MustConnect()
		defer browser.MustClose()
		slog.Debug("Browser connected successfully")
		videoURL := "https://www.youtube.com/watch?v=" + videoID
		slog.Debug("Creating new page with context")
		page = browser.Context(ctx).MustPage(videoURL)
		// defer page.Close()

	}

	slog.Info("browser", "page", page)
	page.SetUserAgent(&proto.NetworkSetUserAgentOverride{
		UserAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/145.0.0.0 Safari/537.36",
	})

	slog.Debug("Waiting for page to stabilize (5 seconds)")
	err = page.WaitDOMStable(5*time.Second, 5)
	if err != nil {
		slog.Error("Failed to wait for page stability", "error", err)
		return nil, fmt.Errorf("failed to wait for load: %w", err)
	}
	slog.Debug("Page load successfully")
	time.Sleep(3 * time.Second)

	// Get transcript
	slog.Debug("Starting transcript retrieval", "videoID", videoID)
	transcript, err := getVideoTranscript(ctx, page, browser)
	if err != nil {
		slog.Error("Failed to get transcript", "error", err, "videoID", videoID)
		return nil, fmt.Errorf("failed to get transcript: %w", err)
	}

	if transcript == nil || len(transcript.TranscriptChunks()) == 0 {
		slog.Error("Transcript is nil", "videoID", videoID)
		return nil, fmt.Errorf("transcript is nil")
	}
	slog.Debug("Transcript retrieved successfully", "chunks", len(transcript.TranscriptChunks()))

	slog.Debug("GetVideoWithTranscript completed successfully", "videoID", videoID)
	return &Video{
		// Metadata:   metadata,
		Transcript: transcript,
	}, nil
}

// getVideoMetadata retrieves metadata for a specific video ID
func getVideoMetadata(ctx context.Context, page *rod.Page, browser *rod.Browser) (*VideoMetadata, error) {
	// Check if page is ready and get page info
	slog.Debug("Checking if page is ready for JavaScript execution")
	pageInfo := page.MustEval(`() => {
		return {
			readyState: document.readyState,
			hasBody: document.querySelector('body') !== null,
			url: window.location.href,
			title: document.title,
			hasYouTubeElements: document.querySelector('#title') !== null || document.querySelector('h1') !== null
		};
	}`)
	var info map[string]interface{}
	pageInfo.Unmarshal(&info)
	slog.Debug("Page info", "pageInfo", info)

	// Extract metadata using multiple selector strategies
	slog.Debug("Starting JavaScript execution for metadata extraction")

	// Use MustEval with better error context
	defer func() {
		if r := recover(); r != nil {
			slog.Error("JavaScript execution panicked", "panic", r)
		}
	}()

	// // Simple test to ensure JavaScript execution works
	// slog.Debug("Testing basic JavaScript execution")
	// testResult := page.MustEval(`() => {
	// 	return {
	// 		url: window.location.href,
	// 		hasH1: document.querySelector('h1') !== null,
	// 		h1Count: document.querySelectorAll('h1').length
	// 	};
	// }`)
	// var testData map[string]interface{}
	// testResult.Unmarshal(&testData)
	// slog.Debug("Basic JS test result", "testData", testData)

	//
	// //
	page.MustEval(`() => { document.getElementById('expand')?.click(); }`)
	time.Sleep(5 * time.Second)

	// var metadata map[string]interface{}
	// err = evalResult.Unmarshal(&metadata)
	// if err != nil {
	// 	slog.Error("Failed to unmarshal JavaScript result", "error", err)
	// 	return nil, fmt.Errorf("failed to extract metadata: %w", err)
	// }
	// slog.Debug("Metadata unmarshaled successfully", "metadata", metadata)

	// title := getString(metadata["title"])
	// author := getString(metadata["author"])
	// description := getString(metadata["shortDescription"])
	// viewCount := getString(metadata["viewCount"])

	// slog.Debug("Extracted metadata",
	// 	"videoID", videoID,
	// 	"title", title,
	// 	"author", author,
	// 	"viewCount", viewCount,
	// 	"descriptionLength", len(description))

	return &VideoMetadata{}, nil
}

// getVideoTranscript retrieves transcript using YouTube's get_transcript API
func getVideoTranscript(ctx context.Context, page *rod.Page, browser *rod.Browser) (*Transcript, error) {
	// videoURL := fmt.Sprintf("https://www.youtube.com/watch?v=%s", videoID)

	page.MustElement("#expand").MustClick()
	time.Sleep(10 * time.Second)

	// page := browser.Context(ctx).MustPage("")

	// Setup hijacking to capture transcript-related requests BEFORE navigating
	var transcriptData []byte

	router := page.HijackRequests()
	defer func() {
		if err := router.Stop(); err != nil {
			slog.Warn("Failed to stop router", "error", err)
		}
		if err := page.Close(); err != nil {
			slog.Warn("Failed to close page", "error", err)
		}
	}()

	// Capture all requests to see what's happening
	router.MustAdd("*/youtubei/v1/get_transcript*", func(ctx *rod.Hijack) {
		url := ctx.Request.URL().String()
		slog.Debug("hijack:", "url", url)

		// Load the actual response
		err := ctx.LoadResponse(http.DefaultClient, true)
		if err != nil {
			ctx.ContinueRequest(nil)
			return
		}

		// Capture the response
		transcriptData = []byte(ctx.Response.Body())
		slog.Debug("transcriptData captured", "body", string(transcriptData))
	})

	go router.Run()

	// Now navigate to the page
	// page.MustNavigate(videoURL).MustWaitLoad()
	// time.Sleep(3 * time.Second)

	// Try to find and click the "Show transcript" button using JavaScript
	slog.Debug("Looking for transcript button")
	var transcriptClicked bool

	err := rod.Try(func() {
		element, err := page.ElementR("button", "Show transcript")
		if err != nil {
			slog.Debug("ElementR failed", "error", err)
			return
		}
		if element != nil {
			// slog.Debug("Found transcript button, clicking with JavaScript")
			// element.MustEval(`() => this.click()`)
			// slog.Debug("Successfully clicked 'Show transcript' button")
			element.MustClick()

			transcriptClicked = true
			time.Sleep(10 * time.Second)
		} else {
			slog.Debug("ElementR returned nil element")
		}
	})

	if err != nil {
		slog.Debug("ElementR rod.Try failed", "error", err)
	}

	if !transcriptClicked {
		slog.Warn("Could not find or click transcript button")
	}

	// Wait for the transcript request to be made
	timeout := time.Now().Add(10 * time.Second)
	for time.Now().Before(timeout) {
		if len(transcriptData) > 0 {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}

	if len(transcriptData) == 0 {
		slog.Warn("No transcript API data")
		return nil, fmt.Errorf("no transcript API data captured")
	}

	var transcript Transcript
	err = json.Unmarshal(transcriptData, &transcript)
	if err != nil {
		slog.Error("Failed to parse transcript JSON", "error", err)
		return nil, fmt.Errorf("failed to parse transcript JSON: %w", err)
	}

	// Parse the captured JSON response from get_transcript API
	return &transcript, nil
}

// Markdown returns the video content as markdown with chapters and transcripts.
func (v *Video) Markdown() string {
	// Parse chapters from description
	var chapters []Chapter
	// // lines := strings.Split(v.Metadata.ShortDescription, "\n")
	// for _, line := range lines {
	// 	line = strings.TrimSpace(line)
	// 	if line == "" {
	// 		continue
	// 	}

	// 	// HH:MM:SS形式（00:00:00）
	// 	if match := regexp.MustCompile(`(\d{2}:\d{2}:\d{2})\s+(.+)`).FindStringSubmatch(line); match != nil {
	// 		chapters = append(chapters, Chapter{
	// 			start: parseTime(match[1]),
	// 			title: strings.TrimSpace(match[2]),
	// 		})
	// 		// H:MM:SS形式（0:00:00）
	// 	} else if match := regexp.MustCompile(`(\d{1}:\d{2}:\d{2})\s+(.+)`).FindStringSubmatch(line); match != nil {
	// 		// 先頭に0を追加して標準形式に変換
	// 		timeStr := "0" + match[1]
	// 		chapters = append(chapters, Chapter{
	// 			start: parseTime(timeStr),
	// 			title: strings.TrimSpace(match[2]),
	// 		})
	// 		// MM:SS形式（00:00）
	// 	} else if match := regexp.MustCompile(`(\d{1,2}:\d{2})\s+(.+)`).FindStringSubmatch(line); match != nil {
	// 		parts := strings.Split(match[1], ":")
	// 		minutes, _ := strconv.Atoi(parts[0])
	// 		seconds, _ := strconv.Atoi(parts[1])
	// 		duration := time.Duration(minutes)*time.Minute + time.Duration(seconds)*time.Second
	// 		chapters = append(chapters, Chapter{
	// 			start: duration,
	// 			title: strings.TrimSpace(match[2]),
	// 		})
	// 	}
	// }

	// Generate complete markdown with video metadata and chapters
	var result strings.Builder

	// Add video title and metadata
	// result.WriteString(fmt.Sprintf("# %s\n\n", v.Metadata.Title))
	// result.WriteString(fmt.Sprintf("Author: %s\n", v.Metadata.Author))
	// result.WriteString(fmt.Sprintf("URL: https://www.youtube.com/watch?v=%s\n", v.Metadata.VideoId))
	// result.WriteString(fmt.Sprintf("Length: %s\n", formatDuration(parseTime(v.Metadata.LengthSeconds+"s"))))
	// result.WriteString(fmt.Sprintf("Description: %s\n", v.Metadata.ShortDescription))
	// result.WriteString("\n")

	markdown := v.Transcript.GenerateMarkdown(chapters)
	result.WriteString(markdown)

	return result.String()
}

func getString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
