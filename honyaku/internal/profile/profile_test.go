package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.yml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadDefaults(t *testing.T) {
	p, err := Load(write(t, "name: t\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "t" {
		t.Errorf("Name = %q", p.Name)
	}
	if got := p.SystemPrompt("BASE"); got != "BASE" {
		t.Errorf("SystemPrompt with empty profile = %q", got)
	}
}

func TestSystemPromptComposition(t *testing.T) {
	p, err := Load(write(t, `
style:
  preset: novel
  tone: ですます調
  rules:
    - "ひとを names で呼ぶ"
  system_prompt_extra: "追加指示"
`))
	if err != nil {
		t.Fatal(err)
	}
	got := p.SystemPrompt("BASE")
	for _, want := range []string{"BASE", "ですます調", "小説", "ひとを names で呼ぶ", "追加指示"} {
		if !strings.Contains(got, want) {
			t.Errorf("SystemPrompt に %q がない: %s", want, got)
		}
	}
}

func TestSystemPromptOverride(t *testing.T) {
	p, err := Load(write(t, `
prompt:
  system: "完全上書き"
style:
  tone: ですます調
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := p.SystemPrompt("BASE"); got != "完全上書き" {
		t.Errorf("SystemPrompt = %q", got)
	}
}

func TestValidateErrors(t *testing.T) {
	for _, src := range []string{
		"output:\n  writing_mode: sideways\n",
		"output:\n  direction: up\n",
		"style:\n  preset: poetry\n",
		"chunk:\n  target_chars: 5000\n  max_chars: 3000\n",
	} {
		if _, err := Load(write(t, src)); err == nil {
			t.Errorf("エラーになるべき: %s", src)
		}
	}
}

func TestOutputVertical(t *testing.T) {
	p, err := Load(write(t, "output:\n  writing_mode: vertical-rl\n  direction: rtl\n  font: '\"Noto Serif JP\", serif'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if p.Output.WritingMode != "vertical-rl" || p.Output.Direction != "rtl" {
		t.Errorf("Output = %+v", p.Output)
	}
}
