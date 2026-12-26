package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
)

func TestStatus(t *testing.T) {
	setup(t)
	status := func(want error, texts ...string) {
		t.Helper()
		var out bytes.Buffer
		if err := run(t.Context(), []string{"status"}, &out, &out); !errors.Is(err, want) {
			t.Errorf("err = %v, want %v", err, want)
		}
		for _, text := range texts {
			if !strings.Contains(out.String(), text) {
				t.Errorf("missing %q in:\n%s", text, out.String())
			}
		}
	}
	status(errFailed, "✓ Signed in as ada@example.com    3 devices", "✓ NetBird is connected", "✗ Not receiving files", "birdcp service install")

	var out bytes.Buffer
	_ = run(t.Context(), []string{"status", "-json"}, &out, &out)
	for _, want := range []string{`"signedIn": true`, `"ready": false`, "run `birdcp service install`"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}

	path, err := devices.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	status(errFailed, "✗ Not signed in", "birdcp login", "✓ NetBird is connected")
	other := &devices.Snapshot{Owner: "ada", ManagementURL: "https://other.example"}
	if err := other.Save(path); err != nil {
		t.Fatal(err)
	}
	status(errFailed, "✗ signed in to another NetBird network", "birdcp login")
	netbird := filepath.Join(os.Getenv("HOME"), "bin", "netbird")
	script, err := os.ReadFile(netbird)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(netbird, bytes.Replace(script, []byte(`"connected":true`), []byte(`"connected":false`), 1), 0o755); err != nil {
		t.Fatal(err)
	}
	status(errFailed, "✗ NetBird has lost its management server", "netbird status")
	t.Setenv("PATH", "/nowhere")
	status(errFailed, "netbird command is not installed", "→ see https://docs.netbird.io")
}

func TestDaysAgo(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 30, 0, 0, time.Local)
	for back, want := range map[time.Duration]string{time.Minute: "today", time.Hour: "yesterday", 72 * time.Hour: "3 days ago", -time.Hour: "today"} {
		if got := daysAgo(now.Add(-back), now); got != want {
			t.Errorf("%s: %q, want %q", back, got, want)
		}
	}
}

func TestStoppedLogin(t *testing.T) {
	setup(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var out bytes.Buffer
	if err := run(ctx, []string{"login"}, &out, &out); err == nil {
		t.Fatal("no error")
	}
	if err := stoppedLogin(nil); !strings.Contains(err.Error(), "not signed in") {
		t.Error(err)
	}
	if err := stoppedLogin(&devices.Snapshot{}); !strings.Contains(err.Error(), "still works") {
		t.Error(err)
	}
}
