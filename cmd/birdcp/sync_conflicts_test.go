package main

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/paolomainardi/birdcp/internal/syncing"
	"github.com/paolomainardi/birdcp/internal/ui"
)

func TestConflicts(t *testing.T) {
	setup(t)
	notes := filepath.Join(os.Getenv("HOME"), "notes")
	if err := os.MkdirAll(filepath.Join(notes, ".stfolder"), 0o755); err != nil {
		t.Fatal(err)
	}
	const old, recent = "a.sync-conflict-20261225-101500-ABCDEFG.txt", "a.sync-conflict-20261226-101500-ABCDEFG.txt"
	for _, name := range []string{"a.txt", old, recent} {
		if err := os.WriteFile(filepath.Join(notes, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	saveSync(t, func(st *syncing.State) {
		st.Folders = []syncing.Folder{{ID: "0123456789ab", Path: notes, Peers: []syncing.Peer{{Device: "desktop"}, {Device: "tablet"}}}}
	})
	out, err := syncOut(t, "list")
	if err != nil || strings.Count(out, "1 file changed on both devices") != 1 || !strings.Contains(out, "birdcp sync conflicts "+notes) {
		t.Errorf("list: %v\n%s", err, out)
	}
	if out, err := syncOut(t, "list", "-json"); err != nil || strings.Count(out, `"conflicts": 1`) != 2 {
		t.Errorf("list -json: %v\n%s", err, out)
	}
	for _, args := range [][]string{{"conflicts"}, {"conflicts", "notes"}, {"conflicts", filepath.Join(notes, "a.txt")}} {
		if out, err := syncOut(t, args...); err != nil || !strings.Contains(out, recent) || !strings.Contains(out, "1  in use") {
			t.Errorf("%v: %v\n%s", args, err, out)
		}
	}
	if out, err := syncOut(t, "conflicts", filepath.Join(notes, "sub")); err != nil || !strings.Contains(out, "No conflicts") {
		t.Errorf("another folder: %v\n%s", err, out)
	}
	// Home directories can be behind a link, and temporary ones are on a Mac.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Dir(notes), link); err != nil {
		t.Fatal(err)
	}
	if out, err := syncOut(t, "conflicts", filepath.Join(link, "notes", "a.txt")); err != nil || !strings.Contains(out, recent) {
		t.Errorf("behind a link: %v\n%s", err, out)
	}
	if out, err := syncOut(t, "resolve", filepath.Join(link, "notes", "a.txt")); !errors.Is(err, errUsage) || !strings.Contains(out, "say what to keep") {
		t.Errorf("behind a link: %v\n%s", err, out)
	}
	file := filepath.Join(notes, "a.txt")
	for want, args := range map[string][]string{
		"say what to keep":         {file},
		"name the one to keep":     {"-keep", "other", file},
		"Usage: birdcp sync resol": {"-keep", "mine", file},
	} {
		if out, err := syncOut(t, append([]string{"resolve"}, args...)...); !errors.Is(err, errUsage) || !strings.Contains(out, want) {
			t.Errorf("%v: %v\n%s", args, err, out)
		}
	}
	if got := syncCandidates("resolve"); !slices.Contains(got, file+"\tchanged on both devices") {
		t.Errorf("completion: %q", got)
	}
	out, err = syncOut(t, "resolve", "-keep", "other", filepath.Join(notes, old))
	if data, _ := os.ReadFile(file); err != nil || string(data) != old || !strings.Contains(out, "1 more version") {
		t.Errorf("one copy: %v, %s\n%s", err, data, out)
	}
	if out, err := syncOut(t, "resolve", "-keep", "both", file); err != nil || !strings.Contains(out, "a (1).txt") {
		t.Errorf("both: %v\n%s", err, out)
	}
	if _, err := syncOut(t, "resolve", file); err == nil || !strings.Contains(err.Error(), "has no conflict") {
		t.Errorf("solved: %v", err)
	}
}

func TestChooseCopy(t *testing.T) {
	for answer, want := range map[string]string{"1\n": "1", "4\n\n3\n": "3", "All\n": "both", "both\n": "both", "n\n": "", "": ""} {
		got, err := chooseCopy(t.Context(), ui.New(io.Discard), bufio.NewReader(strings.NewReader(answer)), syncing.Conflict{Others: make([]syncing.Copy, 2)})
		if err != nil || got != want {
			t.Errorf("%q: %q, %v", answer, got, err)
		}
	}
}
