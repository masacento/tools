package main

import (
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// PhotoExtensions contains common image file extensions
var PhotoExtensions = map[string]bool{
	".heic": true,
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
	".bmp":  true,
	".tiff": true,
	".webp": true,
}

// VideoExtensions contains common video file extensions
var VideoExtensions = map[string]bool{
	".mov":  true,
	".mp4":  true,
	".avi":  true,
	".mkv":  true,
	".wmv":  true,
	".flv":  true,
	".webm": true,
	".m4v":  true,
}

func main() {
	// Default path to Photos Library originals directory
	path := "/Users/masacento/Pictures/Photos Library.photoslibrary/originals"

	// Allow for custom path via command line argument
	if len(os.Args) > 1 {
		path = os.Args[1]
	}

	// Check if directory exists
	info, err := os.Stat(path)
	if err != nil {
		log.Fatalf("Error accessing directory: %v", err)
	}
	if !info.IsDir() {
		log.Fatalf("Provided path is not a directory: %s", path)
	}

	// Initialize size counters
	var photoSize, videoSize, otherSize int64
	var photoCount, videoCount, otherCount int

	// Walk through directory recursively
	err = filepath.WalkDir(path, func(filePath string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // Skip files with errors
		}

		// Skip directories
		if d.IsDir() {
			return nil
		}

		// Get file info
		fileInfo, err := d.Info()
		if err != nil {
			return nil // Skip files with errors
		}

		// Get file extension (lowercase)
		ext := strings.ToLower(filepath.Ext(filePath))
		size := fileInfo.Size()

		// Categorize by extension
		if PhotoExtensions[ext] {
			photoSize += size
			photoCount++
		} else if VideoExtensions[ext] {
			videoSize += size
			videoCount++
		} else {
			otherSize += size
			otherCount++
		}

		return nil
	})

	if err != nil {
		log.Fatalf("Error walking directory: %v", err)
	}

	// Print results
	fmt.Printf("Photos (%d files): %s\n", photoCount, formatBytes(photoSize))
	fmt.Printf("Videos (%d files): %s\n", videoCount, formatBytes(videoSize))
	fmt.Printf("Other files (%d): %s\n", otherCount, formatBytes(otherSize))
	fmt.Printf("Total (%d files): %s\n", photoCount+videoCount+otherCount, formatBytes(photoSize+videoSize+otherSize))
}

// formatBytes converts bytes to human-readable format
func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
