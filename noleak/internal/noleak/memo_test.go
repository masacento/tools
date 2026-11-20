package noleak

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveSavesDisplayedMemoAndExactKey(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "vault")
	data := filepath.Join(base, "archive")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	key := "ghp_A6mB8nC2pD4qE9rF3sG7tH1uJ5kL0vW6xY8z"
	path := filepath.Join(root, "運用.md")
	content := "---\ntitle: サービス運用\ndate: 2026-09-04\n---\n\nAPI_KEY=" + key + "\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(Config{Root: root, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	f := Finding{ID: "1234567890abcdef", Path: "運用.md", Line: 6, Rule: "github-pat", Secret: key, Status: "pending", Analysis: &Analysis{Name: "GitHub公開用キー", Verdict: "secret", Recommendation: "archive", Explanation: "リリースの公開に使用します。"}}
	prepared := s.prepare([]Finding{f})
	f = s.metadata(prepared[0], now())
	s.session.Findings = []Finding{f}
	preview := archiveMemo(f)
	if !strings.Contains(preview.Content, "source_path: \""+path+"\"") || !strings.Contains(preview.Content, "date: \"2026-09-04\"") {
		t.Fatalf("元ファイルの情報がメモにありません: %s", preview.Content)
	}
	if err = s.decide(f.ID, "archive", "secret", ""); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(s.path(preview.Path))
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != preview.Content {
		t.Fatal("表示したメモと保存した内容が一致しません")
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(updated), key) || !strings.Contains(string(updated), "[REMOVED_SECRET]") {
		t.Fatal("元のキーが除去されていません")
	}
	tsv, err := os.Open(s.path("vault.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	defer tsv.Close()
	r := csv.NewReader(tsv)
	r.Comma = '\t'
	records, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[1][5] != key {
		t.Fatal("TSVのキーが一致しません")
	}
	fields := map[string]string{}
	for i, k := range records[0] {
		fields[k] = records[1][i]
	}
	if fields["source_path"] != path || fields["md_title"] != "サービス運用" || fields["note_date"] != "2026-09-04" || fields["explanation"] != f.Analysis.Explanation {
		t.Fatal("TSVのメタデータが一致しません")
	}
}

func TestFailedMemoWriteLeavesSourceUntouched(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "vault")
	data := filepath.Join(base, "archive")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	content := "TOKEN=local-synthetic-key\n"
	path := filepath.Join(root, "source.md")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(Config{Root: root, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	s.session.Findings = s.prepare([]Finding{{ID: "test", Path: "source.md", Line: 1, Secret: "local-synthetic-key", Status: "pending", Analysis: &Analysis{Explanation: "説明"}}})
	if err = os.WriteFile(s.path("notes"), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.decide("test", "archive", "secret", ""); err == nil {
		t.Fatal("保存失敗なのに削除が成功しました")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != content {
		t.Fatal("保存失敗後に元ファイルが変わっています")
	}
}
