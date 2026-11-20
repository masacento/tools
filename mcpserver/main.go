package main

import (
	"log"
	"log/slog"
	"os"

	"github.com/joho/godotenv"
	"github.com/mark3labs/mcp-go/server"

	"github.com/masacento/mcp-server/browser"
	youtube "github.com/masacento/mcp-server/youtubeb"
)

func main() {
	logFile, err := os.OpenFile("/tmp/mymcpserver.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatalf("Failed to open log file: %v", err)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: slog.LevelDebug})))

	godotenv.Load()

	s := server.NewMCPServer(
		"my mcp server",
		"0.2.0",
		server.WithResourceCapabilities(true, true),
		server.WithLogging(),
	)

	s.AddTool(youtube.MCPTool(), youtube.MCPToolHandler)
	// s.AddTool(microblog.MCPTool(), microblog.MCPToolHandler)
	s.AddTool(browser.MCPTool(), browser.MCPToolHandler)

	// fs := folder.NewMCPServer("/Users/chikamif/Downloads")
	// for _, resource := range fs.Resources() {
	// 	s.AddResource(resource, fs.ResourceHandler)
	// }

	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("Server error: %v\n", err)
	}
}

// func testyoutube() {
// 	url := "https://www.youtube.com/watch?v=pQCJmxEOzhs"
// 	video, err := youtube.GetVideo(url)
// 	if err != nil {
// 		log.Fatal(err)
// 	}
// 	log.Printf("chapters: %v", video.ChapterTranscripts())
// }
