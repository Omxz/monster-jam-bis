package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Downloads from GitHub releases: the sim engine, the WoWSims Exporter addon and app updates.

var httpClient = &http.Client{Timeout: 5 * time.Minute}

// Tests point this at a local server.
var githubAPI = "https://api.github.com"

type ghAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type ghRelease struct {
	Tag    string    `json:"tag_name"`
	Assets []ghAsset `json:"assets"`
}

func latestRelease(repo string) (*ghRelease, error) {
	req, _ := http.NewRequest("GET", githubAPI+"/repos/"+repo+"/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MonsterJam/"+version)
	client := &http.Client{Timeout: 20 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub answered %s for %s", res.Status, repo)
	}
	var rel ghRelease
	if err := json.NewDecoder(res.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

func (r *ghRelease) asset(match func(name string) bool) *ghAsset {
	for i := range r.Assets {
		if match(r.Assets[i].Name) {
			return &r.Assets[i]
		}
	}
	return nil
}

func download(url string) ([]byte, error) {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "MonsterJam/"+version)
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("download failed: %s", res.Status)
	}
	return io.ReadAll(io.LimitReader(res.Body, 300<<20))
}

// unzipTo extracts an archive under dir, refusing entries that would land outside it.
// strip removes that many leading folders from each entry.
func unzipTo(data []byte, dir string, strip int) ([]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	root, _ := filepath.Abs(dir)
	var written []string
	for _, f := range zr.File {
		parts := strings.Split(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		if len(parts) <= strip {
			continue
		}
		rel := filepath.Join(parts[strip:]...)
		if rel == "" || rel == "." {
			continue
		}
		target := filepath.Join(root, rel)
		if !strings.HasPrefix(target, root+string(os.PathSeparator)) {
			return nil, fmt.Errorf("unsafe path in archive: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(rc, 300<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		if err := writeAtomic(target, body); err != nil {
			return nil, err
		}
		written = append(written, rel)
	}
	return written, nil
}
