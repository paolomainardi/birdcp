// Package update tells the user about new birdcp releases. It never installs
// anything: that is the job of whatever installed birdcp.
package update

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	latestURL = "https://api.github.com/repos/paolomainardi/birdcp/releases/latest"
	// DownloadPage is for a birdcp that no package manager looks after.
	DownloadPage = "https://github.com/paolomainardi/birdcp/releases/latest"

	checkEvery = 24 * time.Hour
	retryEvery = time.Hour
	// packageDelay gives package repositories time to pick up a release.
	packageDelay = 24 * time.Hour
)

// Release is a published version, without the "v".
type Release struct {
	Version   string    `json:"version"`
	Published time.Time `json:"published"`
}

// DefaultPath is where the last answer is kept.
func DefaultPath() (string, error) {
	dir, err := os.UserCacheDir()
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

// Forget removes the last answer, so no command mentions it.
func Forget(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func fetch(ctx context.Context, url, current string) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "birdcp/"+current)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var answer struct {
		Tag       string    `json:"tag_name"`
		Published time.Time `json:"published_at"`
	}
	if err := json.UnmarshalRead(io.LimitReader(resp.Body, 1<<20), &answer); err != nil {
		return Release{}, err
	}
	r := Release{Version: strings.TrimPrefix(answer.Tag, "v"), Published: answer.Published}
	if _, ok := parse(r.Version); !ok {
		return Release{}, fmt.Errorf("unexpected release %q", answer.Tag)
	}
	return r, nil
}

func save(path string, r Release) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".release-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Installer is what looks after this copy of birdcp.
type Installer struct {
	// Command upgrades it. It is empty when the user downloaded birdcp.
	Command string
	delay   time.Duration
}

// FindInstaller looks at the running file, not at the system: on Linux birdcp
// can come from Homebrew, pacman, Go or a download.
func FindInstaller(ctx context.Context, exe string, fromGo bool) Installer {
	if target, err := filepath.EvalSymlinks(exe); err == nil {
		exe = target
	}
	if strings.Contains(exe, "/Cellar/birdcp/") {
		return Installer{"brew upgrade birdcp", packageDelay}
	}
	if fromGo {
		return Installer{"go install github.com/paolomainardi/birdcp/cmd/birdcp@latest", 0}
	}
	if exec.CommandContext(ctx, "pacman", "-Qqo", exe).Run() == nil {
		return Installer{"sudo pacman -Syu", packageDelay}
	}
	return Installer{}
}

// Available returns the release in path when it is newer than current. The
// installer is only looked up in that case.
func Available(path, current string, installer func() Installer) (Release, Installer, bool) {
	var r Release
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &r) != nil || !newer(r.Version, current) {
		return Release{}, Installer{}, false
	}
	in := installer()
	return r, in, time.Since(r.Published) >= in.delay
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
