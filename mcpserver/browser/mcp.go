package browser

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
)

func MCPTool() mcp.Tool {
	return mcp.NewTool("browser_get_markdown",
		mcp.WithDescription("Get markdown content from a URL using browser"),
		mcp.WithString("url",
			mcp.Required(),
			mcp.Description("URL"),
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

	md, err := GetMarkdown(ctx, url)
	if err != nil {
		return nil, err
	}

	return mcp.NewToolResultText(md), nil
}
