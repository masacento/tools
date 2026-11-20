package microblog

import (
	"context"
	"fmt"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
)

func MCPTool() mcp.Tool {
	return mcp.NewTool("post_microblog",
		mcp.WithDescription("Post a microblog. Twitter(X) or Bluesky is supported."),
		mcp.WithString("text",
			mcp.Required(),
			mcp.Description("The text to post. It must be up to 140 characters."),
		),
	)
}

func MCPToolHandler(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args, ok := request.Params.Arguments.(map[string]interface{})
	if !ok {
		return mcp.NewToolResultError("Invalid arguments format"), nil
	}

	text, ok := args["text"].(string)
	if !ok {
		return mcp.NewToolResultError("Text parameter is required and must be a string"), nil
	}

	var url string
	var err error
	if os.Getenv("BLUESKY_HANDLE") != "" {
		url, err = PostBluesky(text)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
	} else if os.Getenv("TWITTER_HANDLE") != "" {
		url, err = PostTweet(text)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
	}

	return mcp.NewToolResultText(fmt.Sprintf("Microblog posted: %s", url)), nil
}
