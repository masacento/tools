package noleak

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

const maxFile = 20 << 20

type Store struct {
	mu              sync.Mutex
	cfg             Config
	root            *os.Root
	lock            *os.File
	session         Session
	excludePatterns []string
	excludeMatchers []*regexp.Regexp
	lastBackup      string
}

type transaction struct {
	ID      string  `json:"id"`
	Path    string  `json:"path"`
	Before  string  `json:"before"`
	After   string  `json:"after"`
	Delete  bool    `json:"delete"`
	Session Session `json:"session"`
	Note    string  `json:"note"`
}

func openStore(cfg Config) (*Store, error) {
	r, err := os.OpenRoot(cfg.Root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.Data, 0700); err != nil {
		r.Close()
		return nil, err
	}
	if err := os.Chmod(cfg.Data, 0700); err != nil {
		r.Close()
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(cfg.Data, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		r.Close()
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		r.Close()
		return nil, fmt.Errorf("このデータディレクトリは別のnoleakが使用中です")
	}
	s := &Store{cfg: cfg, root: r, lock: lock, session: Session{Root: cfg.Root, Findings: []Finding{}}}
	if b, err := os.ReadFile(s.path("state.json")); err == nil {
		if json.Unmarshal(b, &s.session) != nil || s.session.Root != cfg.Root {
			s.close()
			return nil, fmt.Errorf("保存状態が不正、または対象ディレクトリが異なります")
		}
	} else if !os.IsNotExist(err) {
		s.close()
		return nil, err
	}
	if err := s.recover(); err != nil {
		s.close()
		return nil, err
	}
	if err := s.configureExcludes(); err != nil {
		s.close()
		return nil, err
	}
	for i, f := range s.session.Findings {
		if s.ignoredFinding(f) {
			if reviewable(f) {
				f.Status = "excluded"
				f.Secret = ""
				f.Context = ""
				f.AnalysisStatus = "excluded"
				f.AnalysisError = ""
				s.session.Findings[i] = f
			}
			continue
		}
		s.session.Findings[i] = s.metadata(f, s.session.Scanned)
	}
	if err := s.save(s.session); err != nil {
		s.close()
		return nil, err
	}
	return s, nil
}

func (s *Store) close() {
	if s.lock != nil {
		s.lock.Close()
	}
	if s.root != nil {
		s.root.Close()
	}
}
func (s *Store) path(name string) string { return filepath.Join(s.cfg.Data, name) }

func writeAtomic(path string, b []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".noleak-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(mode); err == nil {
		_, err = f.Write(b)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncDir(filepath.Dir(path))
}

func syncDir(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}

func (s *Store) save(v Session) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(s.path("state.json"), b, 0600)
}

func appendPrivate(path string, b []byte) error {
	if st, err := os.Lstat(path); err == nil && (!st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0) {
		return fmt.Errorf("追記先は通常ファイルである必要があります")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = f.Chmod(0600); err != nil {
		return err
	}
	if _, err = f.Write(b); err != nil {
		return err
	}
	return f.Sync()
}

func (s *Store) appendNote(id, note string) error {
	marker := "<!-- noleak:" + id + " -->"
	b, err := os.ReadFile(s.path("reviews.md"))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if bytes.Contains(b, []byte(marker)) {
		return nil
	}
	return appendPrivate(s.path("reviews.md"), []byte(marker+"\n"+note+"\n\n"))
}

// CSV quoting with a tab delimiter preserves keys including whitespace/newlines.
// Re-read the durable file and compare every field, not a model's transcription.
func (s *Store) archiveTSV(id, scope string, f Finding, content []byte) error {
	path := s.path("vault.tsv")
	backup := ""
	if scope == "file" {
		backup = "backup-" + id + ".bin"
		if err := writeAtomic(s.path(backup), content, 0600); err != nil {
			return err
		}
		check, err := os.ReadFile(s.path(backup))
		if err != nil || !bytes.Equal(check, content) {
			return fmt.Errorf("ファイル退避の照合に失敗しました")
		}
	}
	a := f.Analysis
	if a == nil {
		a = &Analysis{}
	}
	savedAt := f.ArchivedAt
	if savedAt == "" {
		savedAt = now()
	}
	row := []string{id, savedAt, f.Path, fmt.Sprint(f.Line), f.Rule, f.Secret, digest([]byte(f.Secret)), a.Verdict, a.Explanation, "", "", f.Note, scope, backup, secretName(f), f.DocumentTitle, f.DetectedAt, f.AnalyzedAt, f.SourceFile, f.NoteDate, f.NoteDateSource, f.SourcePath}
	header := []string{"id", "saved_at", "path", "line", "rule", "secret", "sha256", "verdict", "explanation", "usage", "risk", "note", "scope", "backup", "secret_name", "md_title", "detected_at", "analyzed_at", "source_file", "note_date", "note_date_source", "source_path"}
	if old, err := os.ReadFile(path); err == nil && len(old) > 0 {
		r := csv.NewReader(bytes.NewReader(old))
		r.Comma = '\t'
		records, e := r.ReadAll()
		if e != nil {
			return fmt.Errorf("既存TSVを読み込めません")
		}
		if len(records) > 0 && (len(records[0]) == 14 || len(records[0]) == 18 || len(records[0]) == 21) && strings.Join(records[0], "\t") == strings.Join(header[:len(records[0])], "\t") {
			records[0] = header
			for i := 1; i < len(records); i++ {
				for len(records[i]) < len(header) {
					records[i] = append(records[i], "")
				}
			}
			var upgraded bytes.Buffer
			w := csv.NewWriter(&upgraded)
			w.Comma = '\t'
			if e = w.WriteAll(records); e != nil {
				return e
			}
			if e = writeAtomic(path, upgraded.Bytes(), 0600); e != nil {
				return e
			}
		} else if len(records) == 0 || strings.Join(records[0], "\t") != strings.Join(header, "\t") {
			return fmt.Errorf("既存TSVの列が想定と異なります")
		}
	} else if err != nil && !os.IsNotExist(err) {
		return err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = '\t'
	if st, err := os.Stat(path); os.IsNotExist(err) || (err == nil && st.Size() == 0) {
		_ = w.Write(header)
	}
	if err := w.Write(row); err != nil {
		return err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	if err := appendPrivate(path, buf.Bytes()); err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	r := csv.NewReader(file)
	r.Comma = '\t'
	var found bool
	for {
		fields, e := r.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return fmt.Errorf("TSVの読み戻しに失敗しました")
		}
		if len(fields) > 0 && fields[0] == id {
			if len(fields) != len(row) {
				return fmt.Errorf("TSV列数が一致しません")
			}
			for i := range row {
				if fields[i] != row[i] {
					return fmt.Errorf("TSVの値が一致しません")
				}
			}
			found = true
		}
	}
	if !found {
		return fmt.Errorf("TSVに退避した行が見つかりません")
	}
	return syncDir(s.cfg.Data)
}

func (s *Store) recover() error {
	b, err := os.ReadFile(s.path("transaction.json"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var tx transaction
	if json.Unmarshal(b, &tx) != nil {
		return fmt.Errorf("処理ジャーナルが不正です")
	}
	data, _, readErr := s.readSource(tx.Path)
	applied := (tx.Delete && os.IsNotExist(readErr)) || (!tx.Delete && readErr == nil && digest(data) == tx.After)
	if applied {
		if err = s.save(tx.Session); err != nil {
			return err
		}
		s.session = tx.Session
		if err = s.appendNote(tx.ID, tx.Note); err != nil {
			return err
		}
	} else if readErr != nil || digest(data) != tx.Before {
		return fmt.Errorf("中断した処理と元ファイルが一致しません。transaction.jsonを確認してください")
	}
	return os.Remove(s.path("transaction.json"))
}

func relative(root, path string) (string, error) {
	if filepath.IsAbs(path) {
		var err error
		path, err = filepath.Rel(root, path)
		if err != nil {
			return "", err
		}
	}
	path = filepath.Clean(path)
	if !filepath.IsLocal(path) || path == "." || strings.HasPrefix(path, ".git"+string(os.PathSeparator)) {
		return "", fmt.Errorf("対象外のパスです")
	}
	return path, nil
}

func (s *Store) readSource(path string) ([]byte, os.FileMode, error) {
	p, err := relative(s.cfg.Root, path)
	if err != nil {
		return nil, 0, err
	}
	if s.excluded(p) {
		return nil, 0, fmt.Errorf("除外対象のパスです")
	}
	// Refuse final symlinks, including links within the target tree.
	st, err := s.root.Lstat(p)
	if err != nil {
		return nil, 0, err
	}
	if !st.Mode().IsRegular() || st.Size() > maxFile {
		return nil, 0, fmt.Errorf("20 MiB以下の通常ファイルだけを編集できます")
	}
	f, err := s.root.Open(p)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(b) > maxFile {
		return nil, 0, fmt.Errorf("ファイルを読み込めません")
	}
	return b, st.Mode().Perm(), nil
}

func (s *Store) prepare(findings []Finding) []Finding {
	out := make([]Finding, 0, len(findings))
	seen := map[string]bool{}
	for _, f := range findings {
		if s.ignoredFinding(f) {
			continue
		}
		p, err := relative(s.cfg.Root, f.Path)
		if err != nil {
			f.Blocked = "対象ディレクトリ外、または編集できないパスです"
		} else {
			f.Path = p
		}
		if f.Secret == "" || f.Secret == "REDACTED" || strings.Trim(f.Secret, "*• ") == "" {
			f.Blocked = "secretの実値がないため編集できません。redactなしのレポートが必要です"
		}
		if f.Blocked == "" {
			b, _, err := s.readSource(f.Path)
			if err != nil {
				f.Blocked = "元ファイルを安全に読み込めません"
			} else {
				f.Hash = digest(b)
				positions := []int{}
				for off := 0; off < len(b); {
					i := bytes.Index(b[off:], []byte(f.Secret))
					if i < 0 {
						break
					}
					i += off
					if f.Line <= 0 || bytes.Count(b[:i], []byte("\n"))+1 == f.Line {
						positions = append(positions, i)
					}
					off = i + len(f.Secret)
				}
				if len(positions) != 1 {
					f.Blocked = "検出位置を一意に特定できません。再スキャンまたは手動確認が必要です"
				} else {
					f.Start = positions[0]
					f.End = f.Start + len(f.Secret)
					start := max(0, f.Start-240)
					end := min(len(b), f.End+240)
					f.Context = string(b[start:end])
				}
			}
		}
		key := fmt.Sprintf("%s:%d:%s", f.Path, f.Start, digest([]byte(f.Secret)))
		if !seen[key] {
			out = append(out, f)
			seen[key] = true
		}
	}
	return out
}

// Caller holds mu. Validate before scanning and again before saving the report.
func (s *Store) checkImportAllowed() error {
	for _, f := range s.session.Findings {
		if reviewable(f) && !s.cfg.Replace {
			return fmt.Errorf("未処理の項目があります。旧状態をバックアップして再スキャンするには --replace を指定してください")
		}
	}
	if _, err := os.Stat(s.path("transaction.json")); err == nil {
		return fmt.Errorf("中断した処理があります。アプリを再起動してください")
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *Store) importReport(b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkImportAllowed(); err != nil {
		return err
	}
	f, err := parseReport(b)
	if err != nil {
		return err
	}
	v := Session{Root: s.cfg.Root, Scanned: now(), Findings: s.prepare(f), Excludes: s.excludePatterns}
	for i, f := range v.Findings {
		v.Findings[i] = s.metadata(f, v.Scanned)
	}
	backup := ""
	if s.cfg.Replace && len(s.session.Findings) > 0 {
		dir := s.path("state-backups")
		if err = os.MkdirAll(dir, 0700); err != nil {
			return fmt.Errorf("旧状態のバックアップを作成できません: %w", err)
		}
		if err = os.Chmod(dir, 0700); err != nil {
			return err
		}
		backup = filepath.Join(dir, time.Now().UTC().Format("20060102T150405.000000000Z")+"-"+newID()+".json")
		old, marshalErr := json.MarshalIndent(s.session, "", "  ")
		if marshalErr != nil {
			return marshalErr
		}
		if err = writeAtomic(backup, old, 0600); err != nil {
			return fmt.Errorf("旧状態のバックアップに失敗しました: %w", err)
		}
		if err = syncDir(s.cfg.Data); err != nil {
			return err
		}
	}
	if err = s.save(v); err != nil {
		return err
	}
	s.session = v
	s.lastBackup = backup
	return nil
}

func (s *Store) copySession() Session {
	b, _ := json.Marshal(s.session)
	var v Session
	_ = json.Unmarshal(b, &v)
	return v
}

func reviewNote(f Finding, kind string) string {
	b := fmt.Sprintf("## %s · %s\n\n- ファイル: %s:%d\n- ルール: %s\n- 操作: %s\n", now(), f.ID, f.Path, f.Line, f.Rule, kind)
	b += fmt.Sprintf("- secret: %s\n- MDタイトル: %s\n- 検出時刻: %s\n- 判定時刻: %s\n- 退避時刻: %s\n", secretName(f), f.DocumentTitle, f.DetectedAt, f.AnalyzedAt, f.ArchivedAt)
	b += fmt.Sprintf("- 元ノート: %s\n- ノートの日付: %s\n", f.SourceFile, f.NoteDate)
	b += fmt.Sprintf("- 元ファイルパス: %s\n", f.SourcePath)
	if f.Analysis != nil {
		b += fmt.Sprintf("\n判定: %s / 提案: %s\n\n%s\n", f.Analysis.Verdict, f.Analysis.Recommendation, f.Analysis.Explanation)
	}
	if f.Note != "" {
		b += "\nメモ: " + f.Note + "\n"
	}
	return b
}

func (s *Store) decide(id, action, scope, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.recover(); err != nil {
		return err
	}
	i := -1
	for n, f := range s.session.Findings {
		if f.ID == id {
			i = n
			break
		}
	}
	if i < 0 {
		return fmt.Errorf("項目がありません")
	}
	f := s.session.Findings[i]
	if f.Status != "pending" && f.Status != "held" {
		return fmt.Errorf("処理済みです")
	}
	f.Note = note
	f.Updated = now()
	if action == "hold" || action == "keep" {
		v := s.copySession()
		if action == "hold" {
			f.Status = "held"
		} else {
			f.Status = "kept"
			f.Secret = ""
			f.Context = ""
		}
		entry := reviewNote(f, action)
		v.Findings[i] = f
		if err := s.appendNote(newID(), entry); err != nil {
			return err
		}
		if err := s.save(v); err != nil {
			return err
		}
		s.session = v
		return nil
	}
	if action == "archive" && f.Analysis == nil {
		return fmt.Errorf("LLMの判定結果を待ってから退避してください")
	}
	if action != "archive" && action != "discard" {
		return fmt.Errorf("不明な操作です")
	}
	if scope != "secret" && scope != "file" {
		return fmt.Errorf("削除範囲を選んでください")
	}
	if f.Blocked != "" {
		return fmt.Errorf("この項目は自動編集できません: %s", f.Blocked)
	}
	b, mode, err := s.readSource(f.Path)
	if err != nil {
		return fmt.Errorf("元ファイルを読み込めません")
	}
	if digest(b) != f.Hash || f.Start < 0 || f.End > len(b) || string(b[f.Start:f.End]) != f.Secret {
		return fmt.Errorf("元ファイルが変わっています。変更を確認してからアプリを別の--dataで起動し、再スキャンしてください")
	}
	replacement := []byte(removedSecret)
	updated := append(append(append([]byte{}, b[:f.Start]...), replacement...), b[f.End:]...)
	v := s.copySession()
	f.Status = action + "_" + scope
	if action == "archive" {
		f.ArchivedAt = now()
	}
	entry := reviewNote(f, f.Status)
	f.Secret = ""
	f.Context = ""
	v.Findings[i] = f
	for n, other := range v.Findings {
		if n == i || other.Path != f.Path || (other.Status != "pending" && other.Status != "held") {
			continue
		}
		if scope == "file" {
			other.Status = "removed_with_file"
			other.Secret = ""
			other.Context = ""
		} else {
			if other.Start < f.End && other.End > f.Start {
				other.Blocked = "処理済みの検出箇所と重複しています。再スキャンしてください"
			} else if other.Start >= f.End {
				delta := len(replacement) - (f.End - f.Start)
				other.Start += delta
				other.End += delta
			}
			other.Hash = digest(updated)
			if other.Start >= 0 && other.End <= len(updated) && other.Blocked == "" {
				other.Line = bytes.Count(updated[:other.Start], []byte("\n")) + 1
				other.Context = string(updated[max(0, other.Start-240):min(len(updated), other.End+240)])
			} else {
				other.Context = ""
			}
		}
		v.Findings[n] = other
	}
	tx := transaction{ID: newID(), Path: f.Path, Before: digest(b), After: digest(updated), Delete: scope == "file", Session: v, Note: entry}
	txBytes, _ := json.Marshal(tx)
	if err = writeAtomic(s.path("transaction.json"), txBytes, 0600); err != nil {
		return err
	}
	if action == "archive" {
		original := s.session.Findings[i]
		original.Note = note
		original.ArchivedAt = f.ArchivedAt
		if err = s.saveArchiveMemo(original); err != nil {
			return fmt.Errorf("退避メモを保存できません。元ファイルは変更していません: %w", err)
		}
		if err = s.archiveTSV(tx.ID, scope, original, b); err != nil {
			return fmt.Errorf("TSV退避・照合に失敗しました。元ファイルは変更していません: %w", err)
		}
	}
	// Check again after durable archival and before changing the source.
	current, _, err := s.readSource(f.Path)
	if err != nil || digest(current) != tx.Before {
		return fmt.Errorf("処理中に元ファイルが変更されました。アプリを再起動してください")
	}
	if scope == "file" {
		err = s.root.Remove(f.Path)
		if err == nil {
			var d *os.File
			d, err = s.root.Open(filepath.Dir(f.Path))
			if err == nil {
				err = d.Sync()
				d.Close()
			}
		}
	} else {
		err = s.replaceSource(f.Path, updated, mode)
	}
	if err != nil {
		return fmt.Errorf("元ファイルを変更できませんでした。アプリを再起動してください")
	}
	if err = s.recover(); err != nil {
		return fmt.Errorf("変更は完了しましたが記録が未完了です。再起動すると復旧します: %w", err)
	}
	return nil
}

func (s *Store) replaceSource(path string, b []byte, mode os.FileMode) error {
	name := filepath.Join(filepath.Dir(path), ".noleak-"+newID())
	f, err := s.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer s.root.Remove(name)
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	if err = s.root.Rename(name, path); err != nil {
		return err
	}
	d, err := s.root.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
