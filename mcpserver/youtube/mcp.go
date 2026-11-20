package youtube

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
)

func MCPTool() mcp.Tool {
	return mcp.NewTool("youtube",
		mcp.WithDescription("Get a YouTube video with transcript from the given URL"),
		mcp.WithString("url",
			mcp.Required(),
			mcp.Description("The URL of the YouTube video"),
		),
	)
}

func MCPToolHandler(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments format"), nil
	}

	url, ok := args["url"].(string)
	if !ok {
		return mcp.NewToolResultError("URL parameter is required and must be a string"), nil
	}

	video, err := GetVideo(url)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	return mcp.NewToolResultText(video.ChapterTranscripts()), nil
}
