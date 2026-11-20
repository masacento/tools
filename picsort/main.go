package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/rwcarlsen/goexif/exif"
)

const (
	dateDirFormat = "2006/1/2"
	noDateDirName = "NODATE"
	minFileSize   = 100 * 1024
)

var supportedExtensions = map[string]struct{}{
	".jpg":  {},
	".jpeg": {},
	".png":  {},
	".heic": {},
	".heif": {},
	".tif":  {},
	".tiff": {},
	".webp": {},
	".avif": {},
}

var supportedVideoExtensions = map[string]struct{}{
	".mp4": {},
	".mov": {},
	".mpg": {},
	".m4v": {},
}

type config struct {
	source string
	target string
	mode   string
	kind   string
	dryRun bool
}

func main() {
	cfg := parseFlags()

	files, err := collectFiles(cfg.source, cfg.kind)
	if err != nil {
		log.Fatalf("scan failed: %v", err)
	}
	if len(files) == 0 {
		fmt.Println("No image files found.")
		return
	}

	successCount := 0
	errorCount := 0
	fallbackCount := 0
	duplicateSkipCount := 0

	for _, path := range files {
		destinationDir, sourceKind, err := classifyDestination(cfg.target, path)
		if err != nil {
			log.Printf("send to %s for %s: %v", noDateDirName, path, err)
			destinationDir = filepath.Join(cfg.target, noDateDirName)
			sourceKind = "nodate"
		}
		if sourceKind == "fs" {
			fallbackCount++
		}

		destinationPath, duplicate, err := resolveDestination(destinationDir, path)
		if err != nil {
			log.Printf("skip %s: %v", path, err)
			errorCount++
			continue
		}
		if duplicate {
			fmt.Printf("[DUPLICATE][%s] %s\n", sourceKind, path)
			duplicateSkipCount++
			continue
		}

		if cfg.dryRun {
			fmt.Printf("[DRYRUN][%s] %s -> %s\n", sourceKind, path, destinationPath)
			successCount++
			continue
		}

		if err := os.MkdirAll(filepath.Dir(destinationPath), 0o755); err != nil {
			log.Printf("mkdir failed for %s: %v", destinationPath, err)
			errorCount++
			continue
		}

		if err := placeFile(path, destinationPath, cfg.mode); err != nil {
			log.Printf("place failed for %s: %v", path, err)
			errorCount++
			continue
		}

		fmt.Printf("[%s] %s -> %s\n", sourceKind, path, destinationPath)
		successCount++
	}

	fmt.Printf(
		"\nCompleted.\nProcessed: %d\nSucceeded: %d\nErrors: %d\nUsed filesystem creation time: %d\n",
		len(files),
		successCount,
		errorCount,
		fallbackCount,
	)
	fmt.Printf("Skipped duplicate files: %d\n", duplicateSkipCount)
}

func parseFlags() config {
	source := flag.String("source", ".", "source directory to scan")
	target := flag.String("target", "./sorted", "target directory")
	mode := flag.String("mode", "copy", "file placement mode: copy or move")
	kind := flag.String("kind", "both", "media kind to process: photo, movie, or both")
	dryRun := flag.Bool("dry-run", false, "print planned actions without changing files")
	flag.Parse()

	switch *mode {
	case "copy", "move":
	default:
		log.Fatalf("unsupported mode %q, use copy or move", *mode)
	}

	switch *kind {
	case "photo", "movie", "both":
	default:
		log.Fatalf("unsupported kind %q, use photo, movie, or both", *kind)
	}

	return config{
		source: *source,
		target: *target,
		mode:   *mode,
		kind:   *kind,
		dryRun: *dryRun,
	}
}

func collectFiles(root, kind string) ([]string, error) {
	files := make([]string, 0, 256)

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !isSupported(path, kind) {
			return nil
		}
		if strings.Contains(strings.ToLower(filepath.Base(path)), "thumb") {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Size() < minFileSize {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return files, nil
}

func isSupported(path, kind string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	switch kind {
	case "photo":
		_, ok := supportedExtensions[ext]
		return ok
	case "movie":
		_, ok := supportedVideoExtensions[ext]
		return ok
	case "both":
		if _, ok := supportedExtensions[ext]; ok {
			return true
		}
		_, ok := supportedVideoExtensions[ext]
		return ok
	default:
		return false
	}
}

func deriveTimestamp(path string) (time.Time, string, error) {
	if ts, err := readEXIFTimestamp(path); err == nil {
		return ts, "exif", nil
	}

	ts, err := readFileCreationTime(path)
	if err != nil {
		return time.Time{}, "", err
	}
	return ts, "fs", nil
}

func classifyDestination(targetRoot, path string) (string, string, error) {
	timestamp, sourceKind, err := deriveTimestamp(path)
	if err != nil {
		return "", "", err
	}

	return filepath.Join(targetRoot, timestamp.Format(dateDirFormat)), sourceKind, nil
}

func readEXIFTimestamp(path string) (time.Time, error) {
	file, err := os.Open(path)
	if err != nil {
		return time.Time{}, err
	}
	defer file.Close()

	meta, err := exif.Decode(file)
	if err != nil {
		return time.Time{}, err
	}

	ts, err := meta.DateTime()
	if err != nil {
		return time.Time{}, err
	}

	return ts, nil
}

func readFileCreationTime(path string) (time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return time.Time{}, errors.New("filesystem metadata unavailable")
	}

	return time.Unix(int64(stat.Birthtimespec.Sec), int64(stat.Birthtimespec.Nsec)), nil
}

func resolveDestination(dir, sourcePath string) (string, bool, error) {
	filename := filepath.Base(sourcePath)
	ext := filepath.Ext(filename)
	name := strings.TrimSuffix(filename, ext)

	candidate := filepath.Join(dir, filename)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate, false, nil
	} else if err != nil {
		return "", false, err
	}

	same, err := filesMatch(sourcePath, candidate)
	if err != nil {
		return "", false, err
	}
	if same {
		return candidate, true, nil
	}

	for i := 1; ; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s_%d%s", name, i, ext))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate, false, nil
		} else if err != nil {
			return "", false, err
		}

		same, err := filesMatch(sourcePath, candidate)
		if err != nil {
			return "", false, err
		}
		if same {
			return candidate, true, nil
		}
	}
}

func filesMatch(leftPath, rightPath string) (bool, error) {
	leftInfo, err := os.Stat(leftPath)
	if err != nil {
		return false, err
	}
	rightInfo, err := os.Stat(rightPath)
	if err != nil {
		return false, err
	}
	if leftInfo.Size() != rightInfo.Size() {
		return false, nil
	}

	leftHash, err := fileHash(leftPath)
	if err != nil {
		return false, err
	}
	rightHash, err := fileHash(rightPath)
	if err != nil {
		return false, err
	}

	return leftHash == rightHash, nil
}

func fileHash(path string) ([32]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return [32]byte{}, err
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return [32]byte{}, err
	}

	sum, err := hashSum(hasher)
	if err != nil {
		return [32]byte{}, err
	}

	return sum, nil
}

func hashSum(hasher hash.Hash) ([32]byte, error) {
	sum := hasher.Sum(nil)
	if len(sum) != sha256.Size {
		return [32]byte{}, fmt.Errorf("unexpected hash length %d", len(sum))
	}

	var fixed [32]byte
	copy(fixed[:], sum)
	return fixed, nil
}

func placeFile(source, destination, mode string) error {
	switch mode {
	case "move":
		return os.Rename(source, destination)
	case "copy":
		return copyFile(source, destination)
	default:
		return fmt.Errorf("unsupported mode %q", mode)
	}
}

func copyFile(source, destination string) error {
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()

	info, err := src.Stat()
	if err != nil {
		return err
	}

	dst, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_EXCL, info.Mode())
	if err != nil {
		return err
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return err
	}

	return nil
}
