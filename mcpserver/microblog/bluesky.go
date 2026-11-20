package microblog

import (
	"context"
	"log/slog"
	"os"

	gobot "github.com/danrusei/gobot-bsky"
	"github.com/joho/godotenv"
)

func PostBluesky(text string) (string, error) {
	godotenv.Load()
	handle := os.Getenv("BLUESKY_HANDLE")
	apikey := os.Getenv("BLUESKY_API_KEY")
	server := "https://bsky.social"

	ctx := context.Background()

	slog.Info("Connecting to Bluesky", "handle", handle, "apikey", apikey, "server", server)

	agent := gobot.NewAgent(ctx, server, handle, apikey)
	err := agent.Connect(ctx)
	if err != nil {
		return "", err
	}

	post, err := gobot.NewPostBuilder(text).
		// WithFacet(gobot.Facet_Link, "", "").
		Build()
	if err != nil {
		return "", err
	}

	cid, uri, err := agent.PostToFeed(ctx, post)
	if err != nil {
		return "", err
	}

	slog.Info("Posted to Bluesky", "cid", cid, "uri", uri)

	// Embed Links section
	// =======================================

	// u, err := url.Parse("https://go.dev/")
	// if err != nil {
	// 	log.Fatalf("Parse error, %v", err)
	// }

	// previewUrl, err := url.Parse("https://www.freecodecamp.org/news/content/images/2021/10/golang.png")
	// if err != nil {
	// 	log.Fatalf("Parse error, %v", err)
	// }
	// previewImage := gobot.Image{
	// 	Title: "Golang",
	// 	Uri:   *previewUrl,
	// }
	// previewImageBlob, err := agent.UploadImage(ctx, previewImage)
	// if err != nil {
	// 	log.Fatalf("Parse error, %v", err)
	// }

	// post2, err := gobot.NewPostBuilder("Hello to Go on Bluesky").
	// 	WithExternalLink("Go Programming Language", *u, "Build simple, secure, scalable systems with Go", *previewImageBlob).
	// 	Build()
	// if err != nil {
	// 	fmt.Printf("Got error: %v", err)
	// }

	// cid2, uri2, err := agent.PostToFeed(ctx, post2)
	// if err != nil {
	// 	fmt.Printf("Got error: %v", err)
	// } else {
	// 	fmt.Printf("Succes: Cid = %v , Uri = %v", cid2, uri2)
	// }

	return uri, nil
}
