package noleak

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type Finding struct {
	ID             string    `json:"id"`
	Rule           string    `json:"rule"`
	Description    string    `json:"description"`
	Path           string    `json:"path"`
	Line           int       `json:"line"`
	Confidence     string    `json:"confidence"`
	Secret         string    `json:"secret,omitempty"`
	Context        string    `json:"context,omitempty"`
	Hash           string    `json:"hash,omitempty"`
	Start          int       `json:"start"`
	End            int       `json:"end"`
	Blocked        string    `json:"blocked,omitempty"`
	Status         string    `json:"status"`
	Analysis       *Analysis `json:"analysis,omitempty"`
	AnalysisStatus string    `json:"analysis_status,omitempty"`
	AnalysisError  string    `json:"analysis_error,omitempty"`
	Note           string    `json:"note,omitempty"`
	Updated        string    `json:"updated,omitempty"`
	SecretName     string    `json:"secret_name,omitempty"`
	DocumentTitle  string    `json:"document_title,omitempty"`
	DetectedAt     string    `json:"detected_at,omitempty"`
	AnalyzedAt     string    `json:"analyzed_at,omitempty"`
	ArchivedAt     string    `json:"archived_at,omitempty"`
	SourceFile     string    `json:"source_file,omitempty"`
	SourcePath     string    `json:"source_path,omitempty"`
	NoteDate       string    `json:"note_date,omitempty"`
	NoteDateSource string    `json:"note_date_source,omitempty"`
}

type Analysis struct {
	Name           string `json:"name,omitempty"`
	Verdict        string `json:"verdict"`
	Recommendation string `json:"recommendation"`
	Explanation    string `json:"explanation"`
	Usage          string `json:"usage"`
	Risk           string `json:"risk"`
}

type Session struct {
	Root     string    `json:"root"`
	Scanned  string    `json:"scanned,omitempty"`
	Findings []Finding `json:"findings"`
	Excludes []string  `json:"excludes,omitempty"`
}

type Config struct {
	Root, Data, Addr, Scanner, ScannerConfig, LLM, Model, Import string
	Excludes                                                     []string
	Replace                                                      bool
}

func now() string            { return time.Now().UTC().Format(time.RFC3339Nano) }
func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// Parse current reports, legacy Gitleaks-compatible arrays, and JSONL envelopes.
func parseReport(data []byte) ([]Finding, error) {
	var records []json.RawMessage
	trim := strings.TrimSpace(string(data))
	if trim == "" {
		return nil, fmt.Errorf("レポートが空です")
	}
	if strings.HasPrefix(trim, "[") {
		if err := json.Unmarshal(data, &records); err != nil {
			return nil, fmt.Errorf("JSON配列を読み込めません")
		}
	} else {
		var obj map[string]json.RawMessage
		if json.Unmarshal(data, &obj) == nil && obj["findings"] != nil {
			if err := validateScan(obj["scan"]); err != nil {
				return nil, err
			}
			if err := json.Unmarshal(obj["findings"], &records); err != nil {
				return nil, fmt.Errorf("findings配列が不正です")
			}
		} else {
			for _, line := range strings.Split(trim, "\n") {
				if strings.TrimSpace(line) == "" {
					continue
				}
				var env map[string]json.RawMessage
				if json.Unmarshal([]byte(line), &env) != nil {
					return nil, fmt.Errorf("JSONLを読み込めません")
				}
				if env["scan"] != nil {
					if err := validateScan(env["scan"]); err != nil {
						return nil, err
					}
					continue
				}
				if env["finding"] != nil {
					records = append(records, env["finding"])
				} else {
					records = append(records, json.RawMessage(line))
				}
			}
		}
	}
	out := make([]Finding, 0, len(records))
	for _, raw := range records {
		var v struct {
			RuleID      string `json:"rule_id"`
			Description string `json:"description"`
			Confidence  string `json:"confidence"`
			Match       struct {
				Value   string `json:"value"`
				Full    string `json:"full"`
				Context string `json:"context"`
			} `json:"match"`
			Location struct {
				Path        string `json:"path"`
				StartLine   int    `json:"start_line"`
				StartColumn int    `json:"start_column"`
			} `json:"location"`
			Encodings   []string `json:"encodings"`
			DecodeDepth int      `json:"decode_depth"`
			OldRule     string   `json:"RuleID"`
			File        string   `json:"File"`
			Secret      string   `json:"Secret"`
			StartLine   int      `json:"StartLine"`
			OldMatch    string   `json:"Match"`
		}
		// Match was a string in legacy reports; decode those independently.
		var keys map[string]json.RawMessage
		if json.Unmarshal(raw, &keys) != nil {
			return nil, fmt.Errorf("findingが不正です")
		}
		if keys["Secret"] != nil {
			var old struct {
				RuleID, Description, File, Secret, Match string
				StartLine                                int
			}
			if json.Unmarshal(raw, &old) != nil {
				return nil, fmt.Errorf("旧形式のfindingが不正です")
			}
			out = append(out, Finding{ID: newID(), Rule: old.RuleID, Description: old.Description, Path: old.File, Line: old.StartLine, Secret: old.Secret, Context: old.Match, Status: "pending"})
			continue
		}
		if json.Unmarshal(raw, &v) != nil || v.RuleID == "" {
			return nil, fmt.Errorf("findingの形式が不明です")
		}
		f := Finding{ID: newID(), Rule: v.RuleID, Description: v.Description, Path: v.Location.Path, Line: v.Location.StartLine, Secret: v.Match.Value, Context: v.Match.Context, Status: "pending"}
		f.Confidence = v.Confidence
		if f.Context == "" {
			f.Context = v.Match.Full
		}
		if len(v.Encodings) > 0 || v.DecodeDepth > 0 {
			f.Blocked = "エンコードされた値です。手動で元ファイルを確認してください"
		}
		out = append(out, f)
	}
	return out, nil
}

func validateScan(raw json.RawMessage) error {
	if len(raw) == 0 {
		return nil
	}
	var scan struct {
		State  string `json:"state"`
		Source struct {
			Type string `json:"type"`
		} `json:"source"`
	}
	if json.Unmarshal(raw, &scan) != nil {
		return fmt.Errorf("scan情報が不正です")
	}
	if scan.State != "" && scan.State != "complete" {
		return fmt.Errorf("未完了のスキャンです。完全なレポートで再試行してください")
	}
	if scan.Source.Type != "" && scan.Source.Type != "filesystem" {
		return fmt.Errorf("現在のファイルを扱うfilesystemレポートだけを読み込めます")
	}
	return nil
}
