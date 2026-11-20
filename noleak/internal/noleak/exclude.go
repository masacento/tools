package noleak

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const removedSecret = "[REMOVED_SECRET]"
const removedSecretPattern = "\\[REMOVED_SECRET\\]|^[\\s\\[\\]'\"`\\\\]*REMOVED_SECRET[\\s\\[\\]'\"`\\\\]*$"

var removedSecretMatch = regexp.MustCompile(removedSecretPattern)

func (s *Store) ignoredFinding(f Finding) bool {
	return s.excluded(f.Path) || removedSecretMatch.MatchString(f.Secret)
}

func (s *Store) configureExcludes() error {
	patterns := append([]string{".obsidian"}, s.session.Excludes...)
	patterns = append(patterns, s.cfg.Excludes...)
	seen := map[string]bool{}
	for _, raw := range patterns {
		p := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(raw), "./"), "/")
		if p == "" || filepath.IsAbs(p) || !filepath.IsLocal(p) {
			return fmt.Errorf("--excludeには対象ディレクトリからの相対パターンを指定してください")
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		expr := globRegex(p)
		if strings.Contains(p, "/") {
			expr = "^(?:" + regexp.QuoteMeta(filepath.ToSlash(s.cfg.Root)) + "/)?" + expr + "(?:/|$)"
		} else {
			expr = "(?:^|/)" + expr + "(?:/|$)"
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return fmt.Errorf("除外パターンが不正です: %s", p)
		}
		s.excludePatterns = append(s.excludePatterns, p)
		s.excludeMatchers = append(s.excludeMatchers, re)
	}
	s.session.Excludes = append([]string{}, s.excludePatterns...)
	return nil
}

// *, ? match within a path segment; ** spans directories; **/ also matches root.
func globRegex(pattern string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				i++
				if i+1 < len(pattern) && pattern[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
		}
	}
	return b.String()
}

func (s *Store) excluded(path string) bool {
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(s.cfg.Root, path)
		if err != nil {
			return false
		}
		path = rel
	}
	path = filepath.ToSlash(filepath.Clean(path))
	for _, re := range s.excludeMatchers {
		if re.MatchString(path) {
			return true
		}
	}
	return false
}

// Extend the selected ruleset with a prefilter so excluded files never reach
// Betterleaks detection. Imported reports are filtered independently in prepare.
func (s *Store) scanConfig() (string, func(), error) {
	paths := []string{}
	cleanup := func() {
		for _, p := range paths {
			_ = os.Remove(p)
		}
	}
	write := func(data []byte) (string, error) {
		f, err := os.CreateTemp(s.cfg.Data, ".scanner-*.toml")
		if err != nil {
			return "", err
		}
		paths = append(paths, f.Name())
		if _, err = f.Write(data); err != nil {
			f.Close()
			return "", err
		}
		if err = f.Close(); err != nil {
			return "", err
		}
		return f.Name(), nil
	}
	base := s.cfg.ScannerConfig
	if base == "" {
		base = os.Getenv("BETTERLEAKS_CONFIG")
	}
	if base == "" && os.Getenv("BETTERLEAKS_CONFIG_TOML") != "" {
		var err error
		base, err = write([]byte(os.Getenv("BETTERLEAKS_CONFIG_TOML")))
		if err != nil {
			cleanup()
			return "", nil, err
		}
	}
	extend := "useDefault = true"
	if base != "" {
		abs, err := filepath.Abs(base)
		if err != nil {
			cleanup()
			return "", nil, err
		}
		q, _ := json.Marshal(abs)
		extend = "path = " + string(q)
	}
	regexes := []string{}
	for _, re := range s.excludeMatchers {
		regexes = append(regexes, re.String())
	}
	list, _ := json.Marshal(regexes)
	expr := `matchesAny(attributes["path"], ` + string(list) + `)`
	quoted, _ := json.Marshal(expr)
	markerPatterns, _ := json.Marshal([]string{removedSecretPattern})
	filter, _ := json.Marshal(`matchesAny(finding["secret"], ` + string(markerPatterns) + `)`)
	config := []byte("prefilter = " + string(quoted) + "\nfilter = " + string(filter) + "\n\n[extend]\n" + extend + "\n")
	path, err := write(config)
	if err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}
