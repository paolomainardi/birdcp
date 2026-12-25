package update

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		version, than string
		want          bool
	}{
		{"0.1.3", "0.1.2", true},
		{"0.1.10", "0.1.9", true},
		{"1.0.0", "v0.9.9", true},
		{"0.1.2", "0.1.2", false},
		{"0.1.1", "0.1.2", false},
		{"0.1.3", "dev", false},
		{"0.1.3", "0.2.0-beta", false},
		{"0.1.3", "v0.1.3-0.20261225120000-abcdef123456", false},
		{"", "0.1.2", false},
	} {
		if got := newer(tc.version, tc.than); got != tc.want {
			t.Errorf("newer(%q, %q) = %v", tc.version, tc.than, got)
		}
	}
}

func TestFetch(t *testing.T) {
	answer := `{"tag_name":"v0.1.3","published_at":"2026-12-26T10:00:00Z","other":1}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "birdcp/0.1.2" {
			t.Errorf("user agent = %q", r.UserAgent())
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer srv.Close()
	r, err := fetch(t.Context(), srv.URL, "0.1.2")
	if err != nil || r.Version != "0.1.3" || r.Published.IsZero() {
		t.Fatalf("release = %+v, %v", r, err)
	}
	// What is shown on the terminal can only be a version.
	answer = `{"tag_name":"v0.1.3\u001b[31m"}`
	if r, err := fetch(t.Context(), srv.URL, "0.1.2"); err == nil {
		t.Fatalf("accepted %+v", r)
	}
}

func TestAvailable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache", "release.json")
	brew := Installer{"brew upgrade birdcp", packageDelay}
	for _, tc := range []struct {
		name      string
		age       time.Duration
		installer Installer
		current   string
		want      bool
	}{
		{"downloaded, just published", time.Minute, Installer{}, "0.1.2", true},
		{"package, just published", time.Minute, brew, "0.1.2", false},
		{"package, two days old", 48 * time.Hour, brew, "0.1.2", true},
		{"same version", 48 * time.Hour, Installer{}, "0.1.3", false},
	} {
		if err := save(path, Release{Version: "0.1.3", Published: time.Now().Add(-tc.age)}); err != nil {
			t.Fatal(err)
		}
		_, in, ok := Available(path, tc.current, func() Installer { return tc.installer })
		if ok != tc.want || (ok && in != tc.installer) {
			t.Errorf("%s: %+v, %v", tc.name, in, ok)
		}
	}
	if err := Forget(path); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := Available(path, "0.1.2", func() Installer { return Installer{} }); ok {
		t.Error("a forgotten release is still announced")
	}
	if err := Forget(path); err != nil {
		t.Errorf("forgetting twice: %v", err)
	}
}

func TestFindInstaller(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(path, content string) string {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	owned, downloaded := put("usr/bin/birdcp", ""), put("home/bin/birdcp", "")
	cellar := put("linuxbrew/Cellar/birdcp/0.1.2/bin/birdcp", "")
	link := filepath.Join(dir, "linuxbrew", "birdcp")
	if err := os.Symlink(cellar, link); err != nil {
		t.Fatal(err)
	}
	put("tools/pacman", "#!/bin/sh\n[ \"$1 $2\" = \"-Qqo "+owned+"\" ]\n")
	t.Setenv("PATH", filepath.Join(dir, "tools"))
	for _, tc := range []struct {
		exe    string
		fromGo bool
		want   string
	}{
		{link, false, "brew upgrade birdcp"},
		{owned, false, "sudo pacman -Syu"},
		{downloaded, false, ""},
		{downloaded, true, "go install github.com/paolomainardi/birdcp/cmd/birdcp@latest"},
	} {
		if got := FindInstaller(t.Context(), tc.exe, tc.fromGo).Command; got != tc.want {
			t.Errorf("%s: %q, want %q", tc.exe, got, tc.want)
		}
	}
	// Without pacman, as on Debian or macOS.
	t.Setenv("PATH", dir)
	if got := FindInstaller(t.Context(), owned, false); got != (Installer{}) {
		t.Errorf("without pacman: %+v", got)
	}
}
