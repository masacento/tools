package noleak

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func replaceFixture(t *testing.T) *Store {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "source")
	data := filepath.Join(base, "data")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("API_KEY=synthetic-new\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(Config{Root: root, Data: data, Scanner: "missing-scanner"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	s.session.Findings = []Finding{{ID: "old-pending", Path: "old.md", Secret: "synthetic-old", Status: "pending"}, {ID: "old-held", Path: "held.md", Secret: "synthetic-held", Status: "held"}}
	if err = s.save(s.session); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReplaceBacksUpStateAndKeepsExistingArchives(t *testing.T) {
	s := replaceFixture(t)
	old, err := os.ReadFile(s.path("state.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vault.tsv", "reviews.md"} {
		if err := os.WriteFile(s.path(name), []byte("existing\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.scan(context.Background()); err == nil || !strings.Contains(err.Error(), "--replace") {
		t.Fatalf("スキャン前に--replaceを案内していません: %v", err)
	}
	s.cfg.Replace = true
	report := []byte(`{"schema_version":"1","findings":[{"rule_id":"synthetic","match":{"value":"synthetic-new","full":"API_KEY=synthetic-new"},"location":{"path":"note.md","start_line":1}}],"scan":{"state":"complete","source":{"type":"filesystem"}}}`)
	if err = s.importReport(report); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(s.lastBackup)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backup, old) {
		t.Fatal("バックアップが旧状態と一致しません")
	}
	if len(s.session.Findings) != 1 || s.session.Findings[0].Secret != "synthetic-new" {
		t.Fatal("新結果に置き換わっていません")
	}
	var saved Session
	newState, err := os.ReadFile(s.path("state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(newState, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Findings) != 1 || saved.Findings[0].ID != s.session.Findings[0].ID {
		t.Fatal("新状態が保存されていません")
	}
	for _, name := range []string{"vault.tsv", "reviews.md"} {
		got, err := os.ReadFile(s.path(name))
		if err != nil || string(got) != "existing\n" {
			t.Fatal("既存の退避データが変わりました")
		}
	}
	source, err := os.ReadFile(filepath.Join(s.cfg.Root, "note.md"))
	if err != nil || string(source) != "API_KEY=synthetic-new\n" {
		t.Fatal("元ファイルが変わりました")
	}
}

func TestInvalidReplacementKeepsState(t *testing.T) {
	s := replaceFixture(t)
	s.cfg.Replace = true
	old, err := os.ReadFile(s.path("state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.importReport([]byte(`not JSON`)); err == nil {
		t.Fatal("不正なレポートを受け入れました")
	}
	current, err := os.ReadFile(s.path("state.json"))
	if err != nil || !bytes.Equal(old, current) {
		t.Fatal("不正なレポートで旧状態が失われました")
	}
	if _, err = os.Stat(s.path("state-backups")); !os.IsNotExist(err) {
		t.Fatal("レポート検証前にバックアップを作りました")
	}
}

func TestBackupFailureDoesNotReplaceState(t *testing.T) {
	s := replaceFixture(t)
	s.cfg.Replace = true
	old, err := os.ReadFile(s.path("state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(s.path("state-backups"), []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.importReport([]byte(`{"findings":[]}`)); err == nil {
		t.Fatal("バックアップできないのに置き換えました")
	}
	current, err := os.ReadFile(s.path("state.json"))
	if err != nil || !bytes.Equal(old, current) || len(s.session.Findings) != 2 {
		t.Fatal("バックアップ失敗時に旧状態が変わりました")
	}
}
