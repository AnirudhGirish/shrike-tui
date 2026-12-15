package boards

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// ReleasesURL is the GitHub API endpoint for the latest Vicharak release.
const ReleasesURL = "https://api.github.com/repos/vicharak-in/shrike/releases/latest"

// OTAReceiver is the MicroPython script for Shrike-Fi Wi-Fi flashing.
//
//go:embed ota_receiver.py
var OTAReceiver string

// Asset is a release asset.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

// Release is the subset of the GitHub release payload we use.
type Release struct {
	Tag    string  `json:"tag_name"`
	Name   string  `json:"name"`
	Assets []Asset `json:"assets"`
}

// FetchRelease downloads release metadata.
func FetchRelease(ctx context.Context, client *http.Client, url string) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "shrike-tui")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API: %s", resp.Status)
	}
	var r Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&r); err != nil {
		return nil, err
	}
	return &r, nil
}

// FirmwareAsset selects the firmware asset for a board.
func (r *Release) FirmwareAsset(b Info) (Asset, error) {
	for _, a := range r.Assets {
		if a.Name == b.Firmware {
			return a, nil
		}
	}
	return Asset{}, fmt.Errorf("release %s has no %s asset for %s", r.Tag, b.Firmware, b.Name)
}

// Download fetches an asset into dir (cached by name+size) and returns its path.
func Download(ctx context.Context, client *http.Client, a Asset, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, filepath.Base(a.Name))
	if st, err := os.Stat(dst); err == nil && a.Size > 0 && st.Size() == a.Size {
		return dst, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "shrike-tui")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", a.Name, resp.Status)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(f, io.LimitReader(resp.Body, 64<<20)); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return dst, os.Rename(tmp, dst)
}
