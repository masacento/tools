package convert

import (
	"strings"
	"testing"
)

func TestSanitizeText(t *testing.T) {
	got := SanitizeText("hello\x00world")
	want := "helloworld"
	if got != want {
		t.Errorf("SanitizeText() = %q, want %q", got, want)
	}
}

func TestSanitizeFilename(t *testing.T) {
	got := SanitizeFilename("Hello World / Test")
	want := "Hello_World_-_Test"
	if got != want {
		t.Errorf("SanitizeFilename() = %q, want %q", got, want)
	}
}

func TestTruncateFilename(t *testing.T) {
	got := TruncateFilename("a_very_long_string_that_exceeds_limits_by_a_lot", 20)
	if len(got) > 20 {
		t.Errorf("TruncateFilename() len = %d, want <= 20", len(got))
	}
	if !strings.HasPrefix(got, "a_very_long_string") {
		t.Errorf("TruncateFilename() unexpected result: %q", got)
	}
}
