package convert

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func SanitizeText(text string) string {
	if !utf8.ValidString(text) {
		text = strings.ToValidUTF8(text, "")
	}

	var result strings.Builder
	for _, r := range text {
		if unicode.IsControl(r) && r != '\t' && r != '\n' && r != '\r' && r != ' ' {
			continue
		}
		result.WriteRune(r)
	}
	return result.String()
}

func SanitizeFilename(text string) string {
	text = SanitizeText(text)

	text = strings.ReplaceAll(text, " ", "_")
	text = strings.ReplaceAll(text, "/", "-")
	text = strings.ReplaceAll(text, "\\", "-")
	text = strings.ReplaceAll(text, ":", "-")
	text = strings.ReplaceAll(text, "*", "-")
	text = strings.ReplaceAll(text, "?", "-")
	text = strings.ReplaceAll(text, "\"", "-")
	text = strings.ReplaceAll(text, "'", "-")
	text = strings.ReplaceAll(text, "<", "-")
	text = strings.ReplaceAll(text, ">", "-")
	text = strings.ReplaceAll(text, "|", "-")
	text = strings.ReplaceAll(text, "\t", "_")
	text = strings.ReplaceAll(text, "\n", "_")
	text = strings.ReplaceAll(text, "\r", "_")

	reg := regexp.MustCompile(`[^\x20-\x7E\p{L}\p{N}\p{M}_-]`)
	text = reg.ReplaceAllString(text, "")

	multiUnderscore := regexp.MustCompile(`_{2,}`)
	text = multiUnderscore.ReplaceAllString(text, "_")
	multiHyphen := regexp.MustCompile(`-{2,}`)
	text = multiHyphen.ReplaceAllString(text, "-")

	text = strings.Trim(text, "_-")

	if text == "" {
		text = "untitled"
	}
	return text
}

func TruncateFilename(text string, maxLen int) string {
	if len(text) <= maxLen {
		return text
	}
	cut := text[:maxLen]
	if idx := strings.LastIndex(cut, "_"); idx > 20 {
		return cut[:idx]
	}
	if idx := strings.LastIndex(cut, "-"); idx > 20 {
		return cut[:idx]
	}
	return cut
}
