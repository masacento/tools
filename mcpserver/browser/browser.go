package browser

import (
	"context"
	"time"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

func GetMarkdown(ctx context.Context, url string) (string, error) {
	html, err := GetHTML(ctx, url)
	if err != nil {
		return "", err
	}
	markdown, err := htmltomarkdown.ConvertString(html)
	if err != nil {
		return "", err
	}
	return markdown, nil
}

func GetHTML(ctx context.Context, url string) (string, error) {
	browser := rod.New().Context(ctx)
	if err := browser.Connect(); err != nil {
		return "", err
	}
	defer browser.Close()

	page, err := browser.Page(proto.TargetCreateTarget{URL: url})
	if err != nil {
		return "", err
	}
	defer page.Close()

	if err := page.WaitStable(3 * time.Second); err != nil {
		return "", err
	}

	html, err := page.HTML()
	if err != nil {
		return "", err
	}

	return html, nil
}

// GetScreenshot captures the screenshot of the page.
// return png bytes
func GetScreenshot(ctx context.Context, url string, fullPage bool) ([]byte, error) {
	browser := rod.New().Context(ctx)
	if err := browser.Connect(); err != nil {
		return nil, err
	}
	defer browser.Close()

	page, err := browser.Page(proto.TargetCreateTarget{URL: url})
	if err != nil {
		return nil, err
	}
	defer page.Close()

	if err := page.WaitStable(3 * time.Second); err != nil {
		return nil, err
	}

	pngdata, err := page.Screenshot(fullPage, nil)
	if err != nil {
		return nil, err
	}

	return pngdata, nil
}
