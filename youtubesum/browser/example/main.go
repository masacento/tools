package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"os"
	"time"

	youtube "github.com/masacento/youtubesum/browser"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})))

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	video, err := youtube.GetVideoWithTranscript(ctx, "YzKtlgJ96Wk")
	if err != nil {
		log.Fatal(err)
	}

	videoMarkdown := video.Markdown()
	fmt.Println(videoMarkdown)
}
