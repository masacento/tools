package glossary

import (
	"github.com/masacento/honyaku/internal/usage"

	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := [][2]string{
		{"Apple's", "apple"},
		{"Contracts", "contract"},
		{"success", "success"}, // "ss" is not a plural suffix
		{"  distributed   Systems ", "distributed system"},
		{"API", "api"},
		{"success", "success"},
		{"", ""},
	}
	for _, c := range cases {
		if got := Normalize(c[0]); got != c[1] {
			t.Errorf("Normalize(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestMatchWordBounded(t *testing.T) {
	g := NewGlossary()
	g.Put(Term{Surface: "promise", Ja: "プロミス"})
	g.Put(Term{Surface: "imp", Ja: "小悪魔"})
	g.Put(Term{Surface: "Campbell", Ja: "キャンベル"})

	text := "Promises everywhere. The Promise of Campbell's book. Simple imperatives."
	got := Match(text, g)
	var surfaces []string
	for _, tm := range got {
		surfaces = append(surfaces, tm.Surface)
	}
	// promise matches ("Promises", "Promise"), campbell matches ("Campbell's");
	// "imp" must NOT match inside "imperatives" (word-boundary check).
	want := []string{"campbell", "promise"} // longest-first order
	if len(got) != len(want) {
		t.Fatalf("Match = %v, want %v", surfaces, want)
	}
	for i, w := range want {
		if got[i].Surface != w {
			t.Errorf("Match[%d] = %s, want %s", i, got[i].Surface, w)
		}
	}
}

type fakeLLM struct{ raw string }

func (f fakeLLM) Complete(_ context.Context, _ Prompt) (string, usage.Usage, error) {
	return f.raw, usage.Usage{}, nil
}

func TestDecide(t *testing.T) {
	g := NewGlossary()
	g.Put(Term{Surface: "Thinking in Promises", Kind: "book title", Count: 5})
	g.Put(Term{Surface: "promise", Kind: "technical term", Count: 120})
	// pre-decided term must not be overwritten
	g.Terms["promise"].Ja = "約束"

	raw := `{"terms":[
		{"surface":"promises","ja":"プロミス","kind":"technical term"},
		{"surface":"Thinking in Promises","keep_original":true,"note":"書名は原文のまま"}
	]}`
	if err := applyDecisions(g, raw); err != nil {
		t.Fatal(err)
	}
	if got := g.Get("promise").Ja; got != "約束" {
		t.Errorf("確定済みの訳語が上書きされた: %q", got)
	}
	if got := g.Get("Thinking in Promises").Ja; got != "" {
		t.Errorf("keep_original の語に Ja が入った: %q", got)
	}
	if !g.Get("Thinking in Promises").KeepOriginal {
		t.Error("keep_original が反映されていない")
	}
	if err := applyDecisions(g, `{"terms":[{"surface":"unknown","ja":"謎"}]}`); err != nil {
		t.Fatal(err)
	}
	if g.Get("unknown") != nil {
		t.Error("表に無い語が追加された")
	}
	f := fakeLLM{raw: "no json"}
	if _, _, err := f.Complete(context.Background(), Prompt{}); err != nil {
		t.Fatal(err)
	}
}

func TestSaveLoadMerge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "glossary.yml")

	g := NewGlossary()
	g.Put(Term{Surface: "Orchestra", Display: "Orchestra", Ja: "オーケストラ", Kind: "technical term", Count: 3})
	g.Put(Term{Surface: "Adams", Kind: "person", Count: 2, Note: "人名は原綴り"})
	if err := g.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadGlossary(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Terms) != 2 {
		t.Fatalf("loaded %d terms, want 2", len(loaded.Terms))
	}
	if got := loaded.Get("Adams").Note; got != "人名は原綴り" {
		t.Errorf("note = %q", got)
	}

	// Merge: decided fields survive, counts refresh.
	fresh := NewGlossary()
	fresh.Put(Term{Surface: "orchestra", Count: 9})
	fresh.Put(Term{Surface: "Zeta", Count: 4})
	loaded.Merge(fresh)
	if loaded.Get("orchestra").Count != 9 {
		t.Errorf("count = %d, want 9", loaded.Get("orchestra").Count)
	}
	if loaded.Get("orchestra").Ja != "オーケストラ" {
		t.Error("Merge で訳語が消えた")
	}
	if loaded.Get("orchestra").Display != "Orchestra" {
		t.Errorf("display = %q, want Orchestra", loaded.Get("orchestra").Display)
	}
	if loaded.Get("zeta") == nil {
		t.Error("新語が Merge されていない")
	}

	if _, err := LoadGlossary(filepath.Join(dir, "nope.json")); err == nil {
		t.Error("存在しないファイルが読めた")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mustRead(t, path), "terms:") {
		t.Error("unexpected YAML shape")
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
