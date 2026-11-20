package workspace_test

import (
	"archive/zip"
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masacento/honyaku/internal/epub"
	"github.com/masacento/honyaku/internal/workspace"
)

// TestRoundTrip unpacks and repacks every epub in testdata/epub/ and
// verifies that the set of entries and their contents exactly match the
// original. Epubs added to testdata/epub/ are automatically covered.
func TestRoundTrip(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "testdata", "epub", "*.epub"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Skip("testdata/epub に epub がない")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			book, err := epub.Open(path)
			if err != nil {
				t.Fatalf("開けない: %v", err)
			}
			work := t.TempDir()
			if err := workspace.Unpack(book, path, work); err != nil {
				t.Fatalf("unpack: %v", err)
			}
			out := filepath.Join(t.TempDir(), "out.epub")
			if err := workspace.Pack(work, out); err != nil {
				t.Fatalf("pack: %v", err)
			}
			assertSameZip(t, path, out)
		})
	}
}

func assertSameZip(t *testing.T, wantPath, gotPath string) {
	t.Helper()
	want := openZip(t, wantPath)
	got := openZip(t, gotPath)

	// The set of entries and their contents must match (original order is not
	// checked because some files, e.g. from z-library, are non-conformant and
	// lack a leading mimetype)
	wantEntries := entryMap(t, want)
	gotEntries := entryMap(t, got)
	if len(wantEntries) != len(gotEntries) {
		t.Fatalf("エントリ数が違う: want %d got %d", len(wantEntries), len(gotEntries))
	}
	for name, wb := range wantEntries {
		gb, ok := gotEntries[name]
		if !ok {
			t.Errorf("エントリが無い: %s", name)
			continue
		}
		if !bytes.Equal(wb, gb) {
			t.Errorf("内容が違う: %s", name)
		}
	}
	// OCF requirement: output mimetype must be first and uncompressed
	// (fixed in the output even if the input is non-conformant)
	first := got.File[0]
	if first.Name != "mimetype" || first.Method != zip.Store {
		t.Errorf("mimetype が先頭無圧縮でない: %s method=%d", first.Name, first.Method)
	}
}

func openZip(t *testing.T, path string) *zip.Reader {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("zip を開けない %s: %v", path, err)
	}
	t.Cleanup(func() { r.Close() })
	return &r.Reader
}

func entryMap(t *testing.T, r *zip.Reader) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, f := range r.File {
		if strings.HasSuffix(f.Name, "/") {
			out[f.Name] = nil // directory entries are excluded from content comparison
			continue
		}
		b, _ := readEntry(t, r, f.Name)
		out[f.Name] = b
	}
	return out
}

func readEntry(t *testing.T, r *zip.Reader, name string) ([]byte, error) {
	t.Helper()
	f, err := r.Open(name)
	if err != nil {
		t.Fatalf("エントリを開けない %s: %v", name, err)
	}
	defer f.Close()
	return io.ReadAll(f)
}
