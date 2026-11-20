package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/corona10/goimagehash"
)

var frameNumberPattern = regexp.MustCompile(`(\d+)\.jpg$`)

type frameInfo struct {
	path   string
	number int
	hash   *goimagehash.ImageHash
}

type cluster struct {
	frames []frameInfo
}

type selectionResult struct {
	keepers []frameInfo
	keys    []frameInfo
}

func main() {
	input := flag.String("input", "input.mov", "input video file")
	shotsDir := flag.String("shots", "shots", "directory for extracted frames")
	mode := flag.String("mode", "cluster", "extract|cluster|pipeline|ocr")
	adjacentThreshold := flag.Int("adjacent-threshold", 0, "max pHash distance to treat consecutive frames as the same still image")
	minRunLength := flag.Int("min-run-length", 2, "minimum consecutive duplicate frames required to collapse into one key frame")
	prune := flag.Bool("prune", false, "remove non-representative frames after clustering")
	keysOnly := flag.Bool("keys-only", false, "keep only key frames from runs that meet min-run-length")
	runOCR := flag.Bool("ocr", false, "run OCR and join text after clustering")
	verbose := flag.Bool("verbose", false, "print every cluster")
	flag.Parse()

	switch *mode {
	case "extract":
		if err := extractFrames(*input, *shotsDir); err != nil {
			log.Fatalf("extract failed: %v", err)
		}
	case "cluster":
		if err := clusterShots(*shotsDir, *adjacentThreshold, *minRunLength, *prune, *keysOnly, *verbose); err != nil {
			log.Fatalf("cluster failed: %v", err)
		}
	case "pipeline":
		if err := extractFrames(*input, *shotsDir); err != nil {
			log.Fatalf("extract failed: %v", err)
		}
		if err := clusterShots(*shotsDir, *adjacentThreshold, *minRunLength, *prune, *keysOnly, *verbose); err != nil {
			log.Fatalf("cluster failed: %v", err)
		}
		if *runOCR {
			if err := ocrdir(*shotsDir); err != nil {
				log.Fatalf("ocr failed: %v", err)
			}
			if err := jointext(*shotsDir); err != nil {
				log.Fatalf("join failed: %v", err)
			}
		}
	case "ocr":
		if err := ocrdir(*shotsDir); err != nil {
			log.Fatalf("ocr failed: %v", err)
		}
		if err := jointext(*shotsDir); err != nil {
			log.Fatalf("join failed: %v", err)
		}
	default:
		log.Fatalf("unknown mode: %s", *mode)
	}
}

func extractFrames(input, shotsDir string) error {
	if err := os.MkdirAll(shotsDir, 0755); err != nil {
		return fmt.Errorf("failed to create shots dir: %w", err)
	}

	cmd := exec.Command(
		"./ffmpeg",
		"-y",
		"-i", input,
		"-fps_mode", "passthrough",
		"-q:v", "2",
		filepath.Join(shotsDir, "%06d.jpg"),
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to execute ffmpeg: %w", err)
	}

	log.Printf("frame extraction completed into %s", shotsDir)
	return nil
}

func clusterShots(dir string, adjacentThreshold, minRunLength int, prune, keysOnly, verbose bool) error {
	frames, err := loadFrames(dir)
	if err != nil {
		return err
	}
	if len(frames) == 0 {
		log.Printf("no jpg files found in %s", dir)
		return nil
	}

	clusters, err := buildClusters(frames, adjacentThreshold)
	if err != nil {
		return err
	}

	selection := selectFrames(clusters, minRunLength, keysOnly)
	log.Printf("clustered %d frames into %d retained frames", len(frames), len(selection.keepers))
	log.Printf("detected %d key runs with min-run-length=%d", len(selection.keys), minRunLength)

	if verbose {
		for i, c := range clusters {
			rep := representativeFrame(c)
			first := c.frames[0]
			last := c.frames[len(c.frames)-1]
			isKey := len(c.frames) >= minRunLength
			log.Printf(
				"cluster %03d size=%d key=%t rep=%s span=%05d-%05d",
				i+1,
				len(c.frames),
				isKey,
				filepath.Base(rep.path),
				first.number,
				last.number,
			)
		}
	}

	if prune {
		if err := pruneFrames(frames, selection.keepers); err != nil {
			return err
		}
		log.Printf("removed non-representative frames from %s", dir)
	}

	return nil
}

func loadFrames(dir string) ([]frameInfo, error) {
	var paths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.EqualFold(filepath.Ext(path), ".jpg") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to walk %s: %w", dir, err)
	}

	sort.Slice(paths, func(i, j int) bool {
		return frameNumber(paths[i]) < frameNumber(paths[j])
	})

	frames := make([]frameInfo, 0, len(paths))
	for _, path := range paths {
		hash, err := imageHash(path)
		if err != nil {
			return nil, err
		}
		frames = append(frames, frameInfo{
			path:   path,
			number: frameNumber(path),
			hash:   hash,
		})
	}

	return frames, nil
}

func buildClusters(frames []frameInfo, adjacentThreshold int) ([]cluster, error) {
	clusters := []cluster{{frames: []frameInfo{frames[0]}}}

	for i := 1; i < len(frames); i++ {
		current := frames[i]
		active := &clusters[len(clusters)-1]
		previous := active.frames[len(active.frames)-1]

		adjacentDistance, err := previous.hash.Distance(current.hash)
		if err != nil {
			return nil, fmt.Errorf("failed to compare adjacent frames: %w", err)
		}

		if adjacentDistance <= adjacentThreshold {
			active.frames = append(active.frames, current)
			continue
		}

		clusters = append(clusters, cluster{frames: []frameInfo{current}})
	}

	return clusters, nil
}

func selectFrames(clusters []cluster, minRunLength int, keysOnly bool) selectionResult {
	var result selectionResult
	for _, c := range clusters {
		if len(c.frames) >= minRunLength {
			rep := representativeFrame(c)
			result.keys = append(result.keys, rep)
			result.keepers = append(result.keepers, rep)
			continue
		}

		if keysOnly {
			continue
		}

		result.keepers = append(result.keepers, c.frames...)
	}
	return result
}

func representativeFrame(c cluster) frameInfo {
	return c.frames[len(c.frames)/2]
}

func pruneFrames(frames []frameInfo, keepers []frameInfo) error {
	keeperSet := make(map[string]struct{}, len(keepers))
	for _, frame := range keepers {
		keeperSet[frame.path] = struct{}{}
	}

	for _, frame := range frames {
		if _, keep := keeperSet[frame.path]; keep {
			continue
		}
		if err := os.Remove(frame.path); err != nil {
			return fmt.Errorf("failed to remove %s: %w", frame.path, err)
		}
	}
	return nil
}

func frameNumber(path string) int {
	match := frameNumberPattern.FindStringSubmatch(path)
	if len(match) < 2 {
		return 0
	}
	n, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return n
}

func imageHash(path string) (*goimagehash.ImageHash, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open image %s: %w", path, err)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("failed to decode image %s: %w", path, err)
	}

	hash, err := goimagehash.PerceptionHash(img)
	if err != nil {
		return nil, fmt.Errorf("failed to hash image %s: %w", path, err)
	}

	return hash, nil
}

func ocrdir(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read directory: %v", err)
	}

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		if filepath.Ext(file.Name()) != ".jpg" {
			continue
		}

		path := filepath.Join(dir, file.Name())
		log.Printf("OCRing %s", path)

		cmd := exec.Command("./ocr", path)
		output, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("failed to execute ocr: %v", err)
		}

		if err := os.WriteFile(path+".txt", output, 0644); err != nil {
			return fmt.Errorf("failed to write output: %v", err)
		}
	}

	return nil
}

func jointext(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read directory: %v", err)
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Name() < files[j].Name()
	})

	var joined strings.Builder

	for _, file := range files {
		if file.IsDir() {
			continue
		}

		if filepath.Ext(file.Name()) != ".txt" {
			continue
		}

		path := filepath.Join(dir, file.Name())
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("failed to read file: %v", err)
		}

		joined.Write(content)
	}

	if err := os.WriteFile(filepath.Join(dir, "all.txt"), []byte(joined.String()), 0644); err != nil {
		return fmt.Errorf("failed to write output: %v", err)
	}

	return nil
}
