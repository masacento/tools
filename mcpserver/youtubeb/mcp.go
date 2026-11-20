package youtube

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

// MCPTool returns the MCP tool definition for YouTube video processing
func MCPTool() mcp.Tool {
	return mcp.NewTool("youtube",
		mcp.WithDescription("Get a YouTube video with transcript from the given URL"),
		mcp.WithString("url",
			mcp.Required(),
			mcp.Description("The URL of the YouTube video"),
		),
	)
}

// MCPToolHandler handles the MCP tool request for YouTube video processing
func MCPToolHandler(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments format"), nil
	}

	videoURL, ok := args["url"].(string)
	if !ok {
		return mcp.NewToolResultError("URL parameter is required and must be a string"), nil
	}

	// Extract video ID from URL
	videoID, err := extractVideoID(videoURL)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to extract video ID: %v", err)), nil
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Get video with transcript
	video, err := GetVideoWithTranscript(ctx, videoID)
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("Failed to get video: %v", err)), nil
	}

	// Return the markdown content
	return mcp.NewToolResultText(video.Markdown()), nil
}

// extractVideoID extracts the video ID from a YouTube URL
func extractVideoID(videoURL string) (string, error) {
	// Parse the URL
	u, err := url.Parse(videoURL)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}

	// Handle different YouTube URL formats
	switch {
	case strings.Contains(u.Host, "youtube.com") || strings.Contains(u.Host, "www.youtube.com"):
		// Standard YouTube URL: https://www.youtube.com/watch?v=VIDEO_ID
		if u.Path == "/watch" {
			videoID := u.Query().Get("v")
			if videoID == "" {
				return "", fmt.Errorf("no video ID found in URL")
			}
			return videoID, nil
		}
		return "", fmt.Errorf("unsupported YouTube URL format")

	case strings.Contains(u.Host, "youtu.be"):
		// Short YouTube URL: https://youtu.be/VIDEO_ID
		videoID := strings.TrimPrefix(u.Path, "/")
		if videoID == "" {
			return "", fmt.Errorf("no video ID found in URL")
		}
		return videoID, nil

	default:
		// Maybe it's just a video ID
		if len(videoURL) == 11 && !strings.Contains(videoURL, "/") {
			return videoURL, nil
		}
		return "", fmt.Errorf("unsupported URL format")
	}
}
