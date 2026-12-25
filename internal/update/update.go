// Package update tells the user about new birdcp releases. It never installs
// anything: that is the job of whatever installed birdcp.
package update

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	latestURL    = "https://api.github.com/repos/paolomainardi/birdcp/releases/latest"
	downloadPage = "https://github.com/paolomainardi/birdcp/releases/latest"

	checkEvery = 24 * time.Hour
	retryEvery = time.Hour
	// announceAfter gives package repositories time to pick up a release.
	announceAfter = 24 * time.Hour
)

// release is the part of GitHub's answer that is kept.
type release struct {
	Tag       string    `json:"tag_name"`
	Published time.Time `json:"published_at"`
}

// DefaultPath is where the last answer is kept: next to the device list, which
// the service and the commands already share.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "birdcp", "release.json"), nil
}

// Watch looks for a new release once a day and keeps the answer in path, until
// ctx is done. Commands only read that file, so they never wait.
func Watch(ctx context.Context, path, current string) {
	if _, ok := parse(current); !ok {
		return // a development build
	}
	for {
		// The time of the file also counts while the device sleeps.
		if info, err := os.Stat(path); err != nil || time.Since(info.ModTime()) >= checkEvery {
			if r, err := fetch(ctx, latestURL, current); err == nil {
				_ = save(path, r)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryEvery):
		}
	}
}

func fetch(ctx context.Context, url, current string) (release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("User-Agent", "birdcp/"+current)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return release{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r release
	if err := json.UnmarshalRead(io.LimitReader(resp.Body, 1<<20), &r); err != nil {
		return release{}, err
	}
	if _, ok := parse(r.Tag); !ok {
		return release{}, fmt.Errorf("unexpected release %q", r.Tag)
	}
	return r, nil
}

func save(path string, r release) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Available returns the version in path when it is newer than current.
func Available(path, current string) (string, bool) {
	var r release
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &r) != nil {
		return "", false
	}
	return strings.TrimPrefix(r.Tag, "v"), newer(r.Tag, current) && time.Since(r.Published) >= announceAfter
}

// HowTo says how to upgrade the birdcp that is running. fromGo means that
// `go install` built it.
func HowTo(ctx context.Context, fromGo bool) string {
	exe, err := os.Executable()
	if err != nil {
		return "see " + downloadPage
	}
	return howTo(ctx, exe, fromGo)
}

// howTo looks at the file, not at the system: on Linux birdcp can come from
// Homebrew, pacman, Go or a download.
func howTo(ctx context.Context, exe string, fromGo bool) string {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if target, err := filepath.EvalSymlinks(exe); err == nil {
		exe = target
	}
	switch {
	case strings.Contains(exe, "/Cellar/birdcp/"):
		return "run `brew upgrade birdcp`"
	case exec.CommandContext(ctx, "pacman", "-Qqo", exe).Run() == nil:
		return "run `sudo pacman -Syu`"
	case fromGo:
		return "run `go install github.com/paolomainardi/birdcp/cmd/birdcp@latest`"
	}
	return "see " + downloadPage
}

func newer(version, than string) bool {
	a, okA := parse(version)
	b, okB := parse(than)
	return okA && okB && slices.Compare(a, b) > 0
}

// parse reads "1.2.3", with or without a "v". Pre-releases and development
// builds are not versions to compare.
func parse(version string) ([]uint64, bool) {
	parts := strings.Split(strings.TrimPrefix(version, "v"), ".")
	if len(parts) != 3 {
		return nil, false
	}
	out := make([]uint64, len(parts))
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return nil, false
		}
		out[i] = n
	}
	return out, true
}
