package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/syncing"
)

func TestParseSpeed(t *testing.T) {
	for text, want := range map[string]int64{
		"5MB": 5e6, "5mb": 5e6, "5M": 5e6, "1.5MB/s": 1.5e6, "500kB": 5e5, "10k": 1e4, "1G": 1e9,
		"5": 0, "0": 0, "0MB": 0, "1kB": 0, "-5MB": 0, "5Mbit": 0, "MB": 0, "": 0, "1e9MB": 0, "99999999GB": 0,
	} {
		if got, err := parseSpeed(text); got != want || (err == nil) != (want > 0) {
			t.Errorf("%q: %d, %v, want %d", text, got, err, want)
		}
	}
}

func TestPauseAndLimitCommands(t *testing.T) {
	setup(t)
	// Short: on macOS, the path of a socket has a limit of about 100 characters.
	home, err := os.MkdirTemp("/tmp", "bcp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	saveSync(t, func(st *syncing.State) {
		for _, name := range []string{"notes", "work"} {
			st.Folders = append(st.Folders, syncing.Folder{ID: name, Path: "/h/" + name, Peers: []syncing.Peer{{Device: "desktop", SyncthingID: testSyncthingID}}})
		}
	})
	// In this order: each step starts from the state the one before left.
	for _, step := range []struct {
		args string
		want []string
	}{
		{"pause notes", []string{"Paused notes", "birdcp sync resume /h/notes"}},
		{"list", []string{"/h/notes  desktop  paused", "birdcp sync resume /h/notes"}},
		{"list -json", []string{`"state": "paused"`}},
		{"resume work", []string{"Nothing to resume"}},
		{"resume", []string{"Resumed 1 folder."}},
		{"resume", []string{"Nothing to resume"}},
		{"pause", []string{"Paused 2 folders", "birdcp sync resume"}},
		{"limit", []string{"no speed limit", "birdcp sync limit 5MB"}},
		{"limit 5MB", []string{"5.0 MB per second"}},
		{"limit", []string{"5.0 MB per second", "birdcp sync limit off"}},
		{"list", []string{"5.0 MB per second"}},
		{"list -json", []string{`"limitBytesPerSecond": 5000000`}},
		{"limit off", []string{"no speed limit"}},
	} {
		out, err := syncOut(t, strings.Fields(step.args)...)
		for _, want := range step.want {
			if err != nil || !strings.Contains(out, want) {
				t.Errorf("%s: missing %q in (%v):\n%s", step.args, want, err, out)
			}
		}
	}
	if out, err := syncOut(t, "limit", "fast"); err == nil || !strings.Contains(out, "not a speed") {
		t.Errorf("%v\n%s", err, out)
	}
	if got := candidates([]string{"sync", "resume", ""}, func() []devices.Device { return nil }); !slices.Contains(got, "/h/notes\tin sync with desktop") {
		t.Errorf("candidates: %q", got)
	}
	if got := candidates([]string{"sync", "pause", ""}, func() []devices.Device { return nil }); len(got) != 0 {
		t.Errorf("paused folders are offered to pause: %q", got)
	}
}
