package noleak

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var assignment = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.-]*)\s*[:=]\s*["']?$`)
var filenameDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

func noteDate(path string, data []byte, modified time.Time) (string, string) {
	lines := strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n")
	properties := map[string]string{}
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for _, line := range lines[1:] {
			line = strings.TrimSpace(line)
			if line == "---" || line == "..." {
				break
			}
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			key = strings.ToLower(strings.TrimSpace(key))
			key = strings.NewReplacer("_", "", "-", "", " ", "").Replace(key)
			value = strings.Trim(strings.TrimSpace(value), "\"'")
			if value != "" {
				properties[key] = value
			}
		}
	}
	for _, key := range []string{"date", "created", "createdat", "createddate", "creationdate", "作成日", "作成日時", "日付", "updated", "modified", "updatedat", "modifiedat", "更新日", "更新日時"} {
		if value := properties[key]; value != "" {
			return value, "frontmatter:" + key
		}
	}
	if value := filenameDate.FindString(filepath.Base(path)); value != "" {
		if _, err := time.Parse("2006-01-02", value); err == nil {
			return value, "filename"
		}
	}
	return modified.Format(time.RFC3339), "mtime"
}

func documentTitle(path string, data []byte) string {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".md" && ext != ".markdown" {
		return ""
	}
	lines := strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n")
	frontmatter := len(lines) > 0 && strings.TrimSpace(lines[0]) == "---"
	inFence := false
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if frontmatter {
			if i == 0 {
				continue
			}
			if line == "---" || line == "..." {
				frontmatter = false
				continue
			}
			if strings.HasPrefix(line, "title:") {
				value := strings.TrimSpace(strings.TrimPrefix(line, "title:"))
				if value != "" && value != "|" && value != ">" {
					return strings.Trim(value, "\"'")
				}
			}
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			inFence = !inFence
			continue
		}
		if !inFence && strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[2:]), "#"))
		}
		if !inFence && i > 0 && len(line) > 0 && strings.Trim(line, "=") == "" {
			return strings.TrimSpace(lines[i-1])
		}
	}
	return ""
}

func (s *Store) metadata(f Finding, detected string) Finding {
	if f.SourcePath == "" {
		f.SourcePath = filepath.Join(s.cfg.Root, f.Path)
	}
	if f.SourceFile == "" {
		f.SourceFile = filepath.Base(f.Path)
	}
	if f.DetectedAt == "" {
		f.DetectedAt = detected
	}
	b, _, err := s.readSource(f.Path)
	if err != nil {
		return f
	}
	f.DocumentTitle = documentTitle(f.Path, b)
	if f.NoteDate == "" {
		if st, err := s.root.Stat(f.Path); err == nil {
			f.NoteDate, f.NoteDateSource = noteDate(f.Path, b, st.ModTime())
		}
	}
	if f.SecretName == "" {
		prefix := b[:min(max(f.Start, 0), len(b))]
		if i := bytes.LastIndexByte(prefix, '\n'); i >= 0 {
			prefix = prefix[i+1:]
		}
		if m := assignment.FindStringSubmatch(string(prefix)); len(m) > 1 {
			f.SecretName = m[1]
		}
		for _, line := range strings.Split(f.Context, "\n") {
			if i := strings.Index(line, "用途:"); i >= 0 {
				purpose := strings.TrimSpace(line[i+len("用途:"):])
				if purpose != "" {
					f.SecretName = purpose + " / " + f.SecretName
					break
				}
			}
		}
		if f.SecretName == "" {
			f.SecretName = f.Description
		}
		if f.SecretName == "" {
			f.SecretName = f.Rule
		}
	}
	return f
}

func secretName(f Finding) string {
	if f.Analysis != nil && f.Analysis.Name != "" {
		return f.Analysis.Name
	}
	if f.SecretName != "" {
		return f.SecretName
	}
	return f.Rule
}
