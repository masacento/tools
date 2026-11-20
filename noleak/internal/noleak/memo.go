package noleak

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Memo struct {
	Title       string `json:"title"`
	Date        string `json:"date"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Content     string `json:"content"`
	Hash        string `json:"hash"`
}

// This single formatter supplies both the on-screen preview and the saved file.
func archiveMemo(f Finding) Memo {
	quote := func(value string) string { b, _ := json.Marshal(value); return string(b) }
	m := Memo{Title: secretName(f), Date: f.NoteDate}
	if f.Analysis != nil {
		m.Description = f.Analysis.Explanation
	}
	name := strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path))
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) || r < 32 {
			return '_'
		}
		return r
	}, name)
	runes := []rune(name)
	if len(runes) > 80 {
		name = string(runes[:80])
	}
	m.Path = filepath.Join("notes", name+"-"+f.ID[:min(8, len(f.ID))]+".md")
	sourcePath := f.SourcePath
	if sourcePath == "" {
		sourcePath = f.Path
	}
	m.Content = fmt.Sprintf("---\ntitle: %s\ndate: %s\nsource_file: %s\nsource_path: %s\nsource_title: %s\nsecret: %s\n---\n\n# %s\n\n## 説明\n\n%s\n", quote(m.Title), quote(m.Date), quote(f.SourceFile), quote(sourcePath), quote(f.DocumentTitle), quote(f.Secret), strings.ReplaceAll(m.Title, "\n", " "), m.Description)
	m.Hash = digest([]byte(m.Content))
	return m
}

func (s *Store) saveArchiveMemo(f Finding) error {
	m := archiveMemo(f)
	dir := s.path("notes")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0700); err != nil {
		return err
	}
	path := s.path(m.Path)
	if err := writeAtomic(path, []byte(m.Content), 0600); err != nil {
		return err
	}
	check, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(check, []byte(m.Content)) {
		return fmt.Errorf("退避メモの読み戻し照合に失敗しました")
	}
	return syncDir(s.cfg.Data)
}
