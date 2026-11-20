package folder

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/gabriel-vasile/mimetype"
	"github.com/mark3labs/mcp-go/mcp"
)

// TODO: add watcher
type FolderMCPServer struct {
	Path string
}

func NewMCPServer(path string) *FolderMCPServer {
	return &FolderMCPServer{Path: path}
}

func (f *FolderMCPServer) Resources() []mcp.Resource {
	resources := []mcp.Resource{}

	files, err := os.ReadDir(f.Path)
	if err != nil {
		return nil
	}

	// Get file info with modification times
	fileInfos := make([]os.FileInfo, 0)
	for _, file := range files {
		info, err := os.Stat(f.Path + "/" + file.Name())
		if err != nil {
			continue
		}
		fileInfos = append(fileInfos, info)
	}

	// Sort by modification time, newest first
	sort.Slice(fileInfos, func(i, j int) bool {
		return fileInfos[i].ModTime().After(fileInfos[j].ModTime())
	})

	// Take only the 10 most recent files
	count := 0
	for _, info := range fileInfos {
		if count >= 10 {
			break
		}
		mimetype, _ := mimetype.DetectFile(f.Path + "/" + info.Name())
		resources = append(resources, mcp.NewResource(
			"file://"+info.Name(),
			info.Name(),
			mcp.WithMIMEType(mimetype.String()),
		))
		count++
	}

	return resources
}
func (f *FolderMCPServer) ResourceHandler(ctx context.Context, request mcp.ReadResourceRequest) ([]interface{}, error) {
	filename := strings.TrimPrefix(request.Params.URI, "file://")
	filepath := f.Path + "/" + filename

	contents, err := os.ReadFile(filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Detect mimetype
	mimetype, _ := mimetype.DetectFile(filepath)
	if strings.HasPrefix(mimetype.String(), "image/") {
		return []interface{}{
			mcp.BlobResourceContents{
				URI:      request.Params.URI,
				MIMEType: mimetype.String(),
				Blob:     base64.StdEncoding.EncodeToString(contents),
			},
		}, nil
	}

	return []interface{}{
		mcp.TextResourceContents{
			URI:      request.Params.URI,
			MIMEType: mimetype.String(),
			Text:     string(contents),
		},
	}, nil
}
