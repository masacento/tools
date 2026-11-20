package noleak

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExcludePatterns(t *testing.T) {
	s := &Store{cfg: Config{Root: "/vault", Excludes: []string{"private/**", "**/cache/**", "*.tmp"}}}
	if err := s.configureExcludes(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".obsidian/workspace.json", "nested/.obsidian/workspace-mobile.json", "/vault/.obsidian/plugins/token.json", "private/secret.md", "nested/cache/token.md", "cache/root.md", "notes/foo.tmp"} {
		if !s.excluded(path) {
			t.Errorf("除外されません: %s", path)
		}
	}
	for _, path := range []string{"workspace.json", "notes/.obsidian.md", "notes/private/keep.md", "notes/cache.md", "notes/keep.md"} {
		if s.excluded(path) {
			t.Errorf("対象ノートが除外されました: %s", path)
		}
	}
}

func TestRemovedSecretMatching(t *testing.T) {
	s := &Store{}
	for _, value := range []string{removedSecret, "REMOVED_SECRET", "REMOVED_SECRET]", "[REMOVED_SECRET", "  '[REMOVED_SECRET]'  ", "Bearer [REMOVED_SECRET]", "https://user:[REMOVED_SECRET]@example.invalid"} {
		if !s.ignoredFinding(Finding{Path: "note.md", Secret: value}) {
			t.Errorf("置換文字列が除外されません: %q", value)
		}
	}
	for _, value := range []string{"synthetic-active", "prefix_REMOVED_SECRET_suffix", "REMOVED_SECRET_PART"} {
		if s.ignoredFinding(Finding{Path: "note.md", Secret: value, Context: "PASSWORD=[REMOVED_SECRET] API_KEY=" + value}) {
			t.Errorf("同じ文脈の別secretまで除外しました: %q", value)
		}
	}
}

func TestExclusionsPersistAndRemoveOldPendingFindings(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "source")
	data := filepath.Join(base, "data")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	s, err := openStore(Config{Root: root, Data: data, Excludes: []string{"cache/**"}})
	if err != nil {
		t.Fatal(err)
	}
	s.session.Findings = []Finding{{ID: "workspace", Path: ".obsidian/workspace.json", Status: "pending", Secret: "synthetic"}, {ID: "cache", Path: "cache/file.md", Status: "held", Secret: "synthetic"}, {ID: "marker", Path: "ordinary.md", Status: "pending", Secret: removedSecret}, {ID: "marker-fragment", Path: "ordinary.md", Status: "held", Secret: "REMOVED_SECRET"}, {ID: "note", Path: "notes.md", Status: "pending", Secret: "synthetic"}}
	if err = s.save(s.session); err != nil {
		s.close()
		t.Fatal(err)
	}
	s.close()
	s, err = openStore(Config{Root: root, Data: data})
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	for _, f := range s.session.Findings {
		if f.ID == "note" {
			if f.Status != "pending" {
				t.Fatal("通常ノートの状態が変更されました")
			}
			continue
		}
		if f.Status != "excluded" || f.Secret != "" {
			t.Fatal("既存の除外対象がキューに残っています")
		}
	}
	if len(s.prepare([]Finding{{Path: ".obsidian/workspace.json", Secret: "synthetic"}, {Path: "cache/file.md", Secret: "synthetic"}, {Path: "ordinary.md", Secret: removedSecret}, {Path: "ordinary.md", Secret: "REMOVED_SECRET]"}})) != 0 {
		t.Fatal("レポート読み込みで除外されません")
	}
}

func TestBetterleaksExcludesBeforeDetection(t *testing.T) {
	bin, err := exec.LookPath("betterleaks")
	if err != nil {
		t.Skip("Betterleaks未インストール")
	}
	for _, mode := range []string{"default", "config", "env-path", "env-toml"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("BETTERLEAKS_CONFIG", "")
			t.Setenv("BETTERLEAKS_CONFIG_TOML", "")
			base := t.TempDir()
			root := filepath.Join(base, "source")
			data := filepath.Join(base, "data")
			key := "secret-synthetic"
			if mode == "default" {
				key = "ghp_" + "x9Ra2Kd7Bm4Vt8Wp1Yq6Nc3Hg5Fs0Lj2Za7P"[:36]
			}
			for _, name := range []string{"keep.md", ".obsidian/workspace.json", "nested/.obsidian/plugins/token.json", "cache/file.md", "custom.skip"} {
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(key+"\nPASSWORD=[REMOVED_SECRET]\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			cfg := Config{Root: root, Data: data, Scanner: bin, Excludes: []string{"cache/**"}}
			rules := "prefilter = '''attributes[\"path\"] endsWith \"custom.skip\"'''\nfilter = '''finding[\"secret\"] == \"secret-custom-filter\"'''\n[[rules]]\nid = 'synthetic'\nregex = 'secret-[a-z-]+|\\[?REMOVED_SECRET\\]?'\n"
			if mode != "default" {
				if err := os.WriteFile(filepath.Join(root, "filtered.md"), []byte("secret-custom-filter\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if mode == "default" {
				cfg.Excludes = append(cfg.Excludes, "custom.skip")
			} else {
				basePath := filepath.Join(base, "rules.toml")
				if err := os.WriteFile(basePath, []byte(rules), 0600); err != nil {
					t.Fatal(err)
				}
				switch mode {
				case "config":
					cfg.ScannerConfig = basePath
				case "env-path":
					t.Setenv("BETTERLEAKS_CONFIG", basePath)
				case "env-toml":
					t.Setenv("BETTERLEAKS_CONFIG_TOML", rules)
				}
			}
			s, err := openStore(cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			config, cleanup, err := s.scanConfig()
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "filesystem", root, "--config", config, "--output", "-", "--silent", "--exit-code=0", "--validate=false", "--analyze=false", "--max-decode-depth=0", "--max-archive-depth=0")
			out, err := cmd.Output()
			if err != nil {
				if e, ok := err.(*exec.ExitError); ok {
					t.Fatalf("Betterleaks: %s", e.Stderr)
				}
				t.Fatal(err)
			}
			var report struct {
				Findings []struct {
					Location struct {
						Path string `json:"path"`
					} `json:"location"`
				} `json:"findings"`
			}
			if err = json.Unmarshal(out, &report); err != nil {
				t.Fatal(err)
			}
			if len(report.Findings) != 1 || !strings.HasSuffix(report.Findings[0].Location.Path, "/keep.md") {
				t.Fatalf("検出前の除外が効いていません: %d findings", len(report.Findings))
			}
		})
	}
}
