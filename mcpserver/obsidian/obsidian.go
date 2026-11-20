package main

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// GetODailyNote gets the daily note for the given time.
func GetDailyNote(t time.Time) (string, error) {
	dir := os.Getenv("OBSIDIAN_DAILY_NOTE_PATH")
	today := t.Format("2006-01-02")
	path := filepath.Join(dir, today+".md")
	slog.Debug("Getting Obsidian note", "path", path)
	return GetFile(path)
}

// GetFile gets the file from the given path.
func GetFile(path string) (string, error) {
	url := os.Getenv("OBSIDIAN_REST_API_URL")
	token := os.Getenv("OBSIDIAN_REST_API_TOKEN")

	client := &http.Client{}
	req, err := http.NewRequest("GET", url+"/vault/"+path, nil)
	if err != nil {
		return "", err
	}

	req.Header.Add("Authorization", "Bearer "+token)

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	return string(body), nil
}
