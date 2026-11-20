package writer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"epubtomd/internal/classify"
	"epubtomd/internal/convert"
)

type Options struct {
	KeepImages bool
}

type miscPart struct {
	title string
	body  string
	pos   classify.Kind
}

func Write(outdir string, chapters []classify.RawChapter, decisions []classify.Decision, opt Options, images map[string][]byte) error {
	if err := os.MkdirAll(outdir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	chapNo := 0
	var lastChapFile string
	var frontParts, backParts []miscPart

	for _, d := range decisions {
		rc := chapters[d.Index]
		title := d.Title
		if title == "" {
			title = rc.Title
		}

		switch d.Kind {
		case classify.KindChapter:
			chapNo++
			name := fmt.Sprintf("%02d_%s.md", chapNo, sanitizeForFile(title))
			path := filepath.Join(outdir, name)
			if err := os.WriteFile(path, []byte(rc.Markdown), 0644); err != nil {
				return err
			}
			lastChapFile = path

		case classify.KindFront:
			frontParts = append(frontParts, miscPart{title: title, body: rc.Markdown, pos: d.Kind})

		case classify.KindBack:
			backParts = append(backParts, miscPart{title: title, body: rc.Markdown, pos: d.Kind})

		case classify.KindMergePrev:
			if lastChapFile != "" {
				f, err := os.OpenFile(lastChapFile, os.O_APPEND|os.O_WRONLY, 0644)
				if err != nil {
					return err
				}
				_, err = f.WriteString("\n\n" + rc.Markdown)
				f.Close()
				if err != nil {
					return err
				}
			} else {
				frontParts = append(frontParts, miscPart{title: title, body: rc.Markdown, pos: classify.KindFront})
			}

		case classify.KindSkip:
			// drop
		}
	}

	if len(frontParts) > 0 {
		if err := writeMisc(filepath.Join(outdir, "00_frontmatter.md"), frontParts); err != nil {
			return err
		}
	}

	if len(backParts) > 0 {
		backNo := chapNo + 1
		name := fmt.Sprintf("%02d_backmatter.md", backNo)
		if err := writeMisc(filepath.Join(outdir, name), backParts); err != nil {
			return err
		}
	}

	if opt.KeepImages && len(images) > 0 {
		imgDir := filepath.Join(outdir, "images")
		if err := os.MkdirAll(imgDir, 0755); err != nil {
			return err
		}
		for name, data := range images {
			if err := os.WriteFile(filepath.Join(imgDir, name), data, 0644); err != nil {
				return err
			}
		}
	}

	return nil
}

func writeMisc(path string, parts []miscPart) error {
	var fronts, backs []miscPart
	for _, p := range parts {
		if p.pos == classify.KindFront {
			fronts = append(fronts, p)
		} else {
			backs = append(backs, p)
		}
	}
	ordered := append(fronts, backs...)

	var sb strings.Builder
	for i, p := range ordered {
		if i > 0 {
			sb.WriteString("\n\n---\n\n")
		}
		sb.WriteString("## ")
		sb.WriteString(p.title)
		sb.WriteString("\n\n")
		sb.WriteString(p.body)
	}
	return os.WriteFile(path, []byte(sb.String()), 0644)
}

func sanitizeForFile(text string) string {
	text = convert.SanitizeFilename(text)
	return convert.TruncateFilename(text, 50)
}
