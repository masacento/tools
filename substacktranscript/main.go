package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
)

type Transcription []struct {
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Text    string  `json:"text"`
	Words   []Word  `json:"words"`
	Speaker string  `json:"speaker,omitempty"`
}

type Word struct {
	Word    string  `json:"word"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
	Score   float64 `json:"score"`
	Speaker string  `json:"speaker,omitempty"`
}

// Substack transcription URL pattern
const transcriptionURLPattern = `https://substackcdn\.com/video_upload/post/\d+/[a-f0-9-]+/\d+/transcription\.json(?:\?[^\s"'<>\\]+)?`

// Pre-compiled regular expression for better performance
var transcriptionURLRegex = regexp.MustCompile(transcriptionURLPattern)

// downloadTranscriptionFromURL downloads transcription.json from a Substack URL
func downloadTranscriptionFromURL(url string) (string, error) {
	log.Printf("Accessing URL: %s", url)

	// Launch browser with Rod
	l := launcher.New().Headless(true).Devtools(false)
	defer l.Cleanup()

	browser := rod.New().ControlURL(l.MustLaunch()).MustConnect()
	defer browser.MustClose()

	page := browser.MustPage(url)
	defer page.MustClose()

	// Wait for page to load
	page.MustWaitLoad()
	time.Sleep(3 * time.Second)

	log.Println("Page loaded, searching for transcription data...")

	// Look for Substack transcription URL pattern in page source
	var transcriptionURL string

	// Method 1: Look for Substack video_upload transcription URL pattern
	pageSource, err := page.HTML()
	if err == nil {
		// Look for pattern: https://substackcdn.com/video_upload/post/{id}/{uuid}/{timestamp}/transcription.json with optional query params
		matches := transcriptionURLRegex.FindAllString(pageSource, -1)
		if len(matches) > 0 {
			transcriptionURL = matches[0]
			log.Printf("Found Substack transcription URL: %s", transcriptionURL)
		}
	}

	// Method 2: Look for transcription URLs in script tags if direct pattern not found
	if transcriptionURL == "" {
		scripts, _ := page.Elements("script")
		for _, script := range scripts {
			content, _ := script.Text()
			if strings.Contains(content, "substackcdn.com") && strings.Contains(content, "transcription.json") {
				// Use regex to find transcription URL in script content
				matches := transcriptionURLRegex.FindAllString(content, -1)
				if len(matches) > 0 {
					transcriptionURL = matches[0]
					log.Printf("Found transcription URL in script: %s", transcriptionURL)
					break
				}
			}
		}
	}

	// Download transcription file if URL was found
	if transcriptionURL != "" {
		log.Printf("Downloading from: %s", transcriptionURL)

		// Create request with User-Agent header
		client := &http.Client{}
		req, err := http.NewRequest("GET", transcriptionURL, nil)
		if err != nil {
			return "", fmt.Errorf("failed to create request: %v", err)
		}

		resp, err := client.Do(req)
		if err != nil {
			return "", fmt.Errorf("failed to download transcription: %v", err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				log.Printf("Warning: failed to close response body: %v", err)
			}
		}()

		if resp.StatusCode != 200 {
			return "", fmt.Errorf("failed to download transcription: status %d", resp.StatusCode)
		}

		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return "", fmt.Errorf("failed to read transcription data: %v", err)
		}

		filename := "downloaded_transcription.json"
		err = os.WriteFile(filename, data, 0644)
		if err != nil {
			return "", fmt.Errorf("failed to write transcription file: %v", err)
		}

		log.Printf("Transcription downloaded and saved to: %s", filename)
		return filename, nil
	}

	return "", fmt.Errorf("no transcription data found on the page")
}

// parseAndDisplayTranscription parses and displays the transcription from a file
func parseAndDisplayTranscription(filename string) error {
	log.Printf("Reading transcription file: %s", filename)

	// JSONファイルを読み込む
	jsonData, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("error reading JSON file: %v", err)
	}

	// JSONをパース
	var transcription Transcription
	err = json.Unmarshal(jsonData, &transcription)
	if err != nil {
		return fmt.Errorf("error parsing JSON: %v", err)
	}

	log.Printf("Successfully parsed transcription with %d segments", len(transcription))

	// 時系列順に話者ごとにまとめて発言を処理
	type SpeakerBlock struct {
		Speaker string
		Text    string
	}

	var blocks []SpeakerBlock
	var currentSpeaker string
	var currentTexts []string

	for _, segment := range transcription {
		speaker := segment.Speaker
		text := strings.TrimSpace(segment.Text)

		// スピーカーが指定されていない場合、wordsから取得を試みる
		if speaker == "" && len(segment.Words) > 0 {
			for _, word := range segment.Words {
				if word.Speaker != "" {
					speaker = word.Speaker
					break
				}
			}
		}

		// デフォルトスピーカーを設定
		if speaker == "" {
			speaker = "UNKNOWN"
		}

		// テキストが空でない場合のみ処理
		if text != "" && text != " Music" && text != " Music Music" {
			// 話者が変わった場合、前のブロックを保存
			if currentSpeaker != "" && currentSpeaker != speaker {
				if len(currentTexts) > 0 {
					blocks = append(blocks, SpeakerBlock{
						Speaker: currentSpeaker,
						Text:    strings.Join(currentTexts, " "),
					})
				}
				currentTexts = []string{}
			}

			currentSpeaker = speaker
			currentTexts = append(currentTexts, text)
		}
	}

	// 最後のブロックを追加
	if currentSpeaker != "" && len(currentTexts) > 0 {
		blocks = append(blocks, SpeakerBlock{
			Speaker: currentSpeaker,
			Text:    strings.Join(currentTexts, " "),
		})
	}

	// 時系列順に話者ブロックを表示
	fmt.Println("=== TRANSCRIPTION OUTPUT ===")
	for _, block := range blocks {
		fmt.Printf("%s: %s\n\n", block.Speaker, block.Text)
	}

	return nil
}

func main() {
	// コマンドライン引数をチェック
	args := os.Args[1:]

	var filename string
	var err error

	if len(args) > 0 && strings.HasPrefix(args[0], "http") {
		// URLが指定された場合、動画URLからtranscription.jsonを取得
		url := args[0]
		log.Printf("URL mode: %s", url)

		filename, err = downloadTranscriptionFromURL(url)
		if err != nil {
			log.Fatal("Failed to download transcription from URL:", err)
		}
	} else if len(args) > 0 {
		// ファイル名が指定された場合
		filename = args[0]
		log.Printf("File mode: %s", filename)
	} else {
		// デフォルトでローカルファイルを使用
		filename = "transcription.json"
		log.Printf("Default mode: %s", filename)
	}

	// transcription.jsonをパースして表示
	err = parseAndDisplayTranscription(filename)
	if err != nil {
		log.Fatal("Failed to parse transcription:", err)
	}
}
