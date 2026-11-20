package convert

import (
	"strings"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown"
	"github.com/PuerkitoBio/goquery"
)

type Options struct {
	KeepImages   bool
	ResolveImage func(srcAttr string) (outName string, ok bool)
}

func ToMarkdown(xhtml string, opt Options) (string, error) {
	converter := htmltomarkdown.NewConverter("", true, nil)

	converter.AddRules(htmltomarkdown.Rule{
		Filter: []string{"img"},
		Replacement: func(content string, selec *goquery.Selection, options *htmltomarkdown.Options) *string {
			if !opt.KeepImages {
				empty := ""
				return &empty
			}
			src, _ := selec.Attr("src")
			if src == "" {
				empty := ""
				return &empty
			}
			outName, ok := opt.ResolveImage(src)
			if !ok {
				empty := ""
				return &empty
			}
			alt := selec.AttrOr("alt", "")
			md := "![" + alt + "](images/" + outName + ")"
			return &md
		},
	})

	converter.AddRules(htmltomarkdown.Rule{
		Filter: []string{"a"},
		Replacement: func(content string, selec *goquery.Selection, options *htmltomarkdown.Options) *string {
			t := selec.AttrOr("epub:type", "")
			href := selec.AttrOr("href", "")
			if t == "rearnote" || t == "noteref" || strings.HasSuffix(href, ".xhtml") || strings.Contains(href, "#") {
				text := selec.Text()
				return &text
			}
			return nil
		},
	})

	md, err := converter.ConvertString(xhtml)
	if err != nil {
		return "", err
	}
	md = SanitizeText(md)
	return md, nil
}
