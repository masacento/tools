package main

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/hex"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "github.com/joho/godotenv/autoload"
)

const (
	// The prefix used in S3 to store YouTube summaries
	s3Prefix = "youtube"
)

func init() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

// extractFirstHeader extracts the first # header from markdown content and converts it to a filename
func extractFirstHeader(content []byte) (string, error) {
	scanner := bufio.NewScanner(strings.NewReader(string(content)))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Check if line starts with #
		if strings.HasPrefix(line, "#") {
			// Remove all # symbols and trim whitespace
			title := strings.TrimSpace(strings.TrimLeft(line, "#"))

			// Convert to filename-safe string
			// Replace common problematic characters
			title = strings.ReplaceAll(title, "/", "_")
			title = strings.ReplaceAll(title, "\\", "_")
			title = strings.ReplaceAll(title, ":", "_")
			title = strings.ReplaceAll(title, "*", "_")
			title = strings.ReplaceAll(title, "?", "_")
			title = strings.ReplaceAll(title, "\"", "_")
			title = strings.ReplaceAll(title, "<", "_")
			title = strings.ReplaceAll(title, ">", "_")
			title = strings.ReplaceAll(title, "|", "_")

			// Remove any remaining special characters (keep alphanumeric, spaces, hyphens, underscores, and Japanese characters)
			reg := regexp.MustCompile(`[^\p{L}\p{N}\s\-_]`)
			title = reg.ReplaceAllString(title, "")

			// Trim spaces and convert spaces to underscores
			title = strings.TrimSpace(title)
			title = strings.ReplaceAll(title, " ", "_")

			// Remove multiple consecutive underscores
			for strings.Contains(title, "__") {
				title = strings.ReplaceAll(title, "__", "_")
			}

			if title == "" {
				return "", fmt.Errorf("header is empty after sanitization")
			}

			return title + ".md", nil
		}
	}

	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("error reading content: %w", err)
	}

	return "", fmt.Errorf("no header found in markdown content")
}

// calculateMD5 calculates the MD5 hash of byte data
func calculateMD5(data []byte) string {
	hash := md5.Sum(data)
	return hex.EncodeToString(hash[:])
}

// loadLocalMD5Map loads all existing local markdown files and creates a map of MD5 -> filepath
func loadLocalMD5Map(downloadDir string) (map[string]string, error) {
	md5Map := make(map[string]string)

	err := filepath.Walk(downloadDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories and non-markdown files
		if info.IsDir() || !strings.HasSuffix(path, ".md") {
			return nil
		}

		// Read file and calculate MD5
		data, err := os.ReadFile(path)
		if err != nil {
			slog.Warn("Failed to read local file for MD5 check", "path", path, "error", err)
			return nil
		}

		md5Hash := calculateMD5(data)
		md5Map[md5Hash] = path

		return nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to walk download directory: %w", err)
	}

	return md5Map, nil
}

func main() {
	ctx := context.Background()

	// Parse command line arguments for date
	var date string
	flag.StringVar(&date, "date", "", "Date to use for S3 prefix (format: YYYY/M/D)")
	flag.Parse()

	dateStr := date
	if date == "" {
		dateStr = time.Now().Format("2006/1/2")
	}

	downloadDir := "./blobs"

	// Parse the date or use today's date
	var prefix string
	var err error

	prefix = s3Prefix + "/" + dateStr

	fmt.Printf("Downloading .md files from S3 with prefix: %s\n", prefix)
	fmt.Printf("Local download directory: %s\n", downloadDir)

	// Create S3 client
	s3, err := NewS3Client(ctx, getS3URL())
	if err != nil {
		fmt.Printf("Error creating S3 client: %v\n", err)
		os.Exit(1)
	}
	defer s3.Close()

	slog.Info("S3 list", "prefix", prefix)

	// List markdown files with the given prefix and ETag information
	fileInfos, err := s3.ListMarkdownFilesWithETag(ctx, prefix)
	if err != nil {
		fmt.Printf("Error listing files: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\nMarkdown files found in S3:")
	for _, info := range fileInfos {
		fmt.Printf("- %s (MD5: %s, Size: %d bytes)\n", info.Key, info.MD5, info.Size)
	}

	if len(fileInfos) == 0 {
		fmt.Println("No .md files found with the given prefix")
		return
	}

	fmt.Printf("Found %d .md files\n", len(fileInfos))

	// Create download directory structure if it doesn't exist
	if err := os.MkdirAll(downloadDir, 0755); err != nil {
		fmt.Printf("Error creating download directory: %v\n", err)
		os.Exit(1)
	}

	// Load existing local files MD5 map
	fmt.Println("\nLoading local markdown files for MD5 comparison...")
	localMD5Map, err := loadLocalMD5Map(downloadDir)
	if err != nil {
		fmt.Printf("Warning: Failed to load local MD5 map: %v\n", err)
		localMD5Map = make(map[string]string)
	}
	fmt.Printf("Found %d existing local markdown files\n", len(localMD5Map))

	// Download each .md file
	downloadedCount := 0
	duplicateCount := 0

	for _, fileInfo := range fileInfos {
		// Check if file with same MD5 already exists locally
		if existingPath, exists := localMD5Map[fileInfo.MD5]; exists {
			fmt.Printf("Skipping %s (duplicate of %s, MD5: %s)\n", fileInfo.Key, existingPath, fileInfo.MD5)
			duplicateCount++
			continue
		}

		// Download the file content
		data, err := s3.GetFile(ctx, fileInfo.Key)
		if err != nil {
			fmt.Printf("Error downloading %s: %v\n", fileInfo.Key, err)
			continue
		}

		// Extract title from first header
		filename, err := extractFirstHeader(data)
		if err != nil {
			fmt.Printf("Warning: Failed to extract title from %s: %v, using original filename\n", fileInfo.Key, err)
			// Fallback to original filename
			filename = filepath.Base(fileInfo.Key)
		}

		// Extract directory structure from S3 key (format: youtube/YYYY/M/D/...)
		// Remove the s3Prefix and get the directory path
		relativePath := strings.TrimPrefix(fileInfo.Key, s3Prefix+"/")
		dirPath := filepath.Dir(relativePath)

		// Create full local directory path
		fullDirPath := filepath.Join(downloadDir, dirPath)
		if err := os.MkdirAll(fullDirPath, 0755); err != nil {
			fmt.Printf("Error creating directory %s: %v\n", fullDirPath, err)
			continue
		}

		// Create local path with directory structure and extracted filename
		localPath := filepath.Join(fullDirPath, filename)

		// Check if a file with this name already exists
		if _, err := os.Stat(localPath); err == nil {
			// File exists, append a number to make it unique
			ext := filepath.Ext(filename)
			baseName := strings.TrimSuffix(filename, ext)
			counter := 1
			for {
				newFilename := fmt.Sprintf("%s_%d%s", baseName, counter, ext)
				localPath = filepath.Join(fullDirPath, newFilename)
				if _, err := os.Stat(localPath); os.IsNotExist(err) {
					break
				}
				counter++
			}
			fmt.Printf("File %s already exists, saving as %s\n", filename, filepath.Base(localPath))
		}

		// Save the file
		if err := os.WriteFile(localPath, data, 0644); err != nil {
			fmt.Printf("Error saving %s: %v\n", localPath, err)
			continue
		}

		// Display relative path from downloadDir
		relativeDisplayPath := strings.TrimPrefix(localPath, downloadDir+"/")
		fmt.Printf("Downloaded %s -> %s (MD5: %s)\n", fileInfo.Key, relativeDisplayPath, fileInfo.MD5)
		downloadedCount++

		// Add to local MD5 map to prevent downloading the same file twice in the same run
		localMD5Map[fileInfo.MD5] = localPath
	}

	fmt.Printf("\nDownload complete. Downloaded: %d, Skipped (duplicate): %d\n", downloadedCount, duplicateCount)
}

// getS3URL constructs the S3 connection URL from environment variables
func getS3URL() string {
	bucketName := os.Getenv("S3_BUCKET_NAME")
	endpoint := os.Getenv("S3_END_POINT")
	region := os.Getenv("S3_REGION")
	return fmt.Sprintf("s3://%s?region=%s&endpoint=%s", bucketName, region, endpoint)
}
