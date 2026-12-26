package history

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestLog(t *testing.T) {
	l := &Log{filepath.Join(t.TempDir(), "birdcp", "history.jsonl"), 2000}
	if got, err := l.Load(); err != nil || len(got) != 0 {
		t.Fatalf("before the first entry: %v, %v", got, err)
	}
	at := time.Date(2026, 12, 26, 18, 40, 0, 0, time.UTC)
	add := func(name string) {
		t.Helper()
		if err := l.Add(Entry{Time: at, Device: "macbook", Name: name, Kind: File, Files: 1, Size: 5, Path: "/in/" + name}); err != nil {
			t.Fatal(err)
		}
	}
	add("a\nb")
	// A crash halfway, then a new entry.
	f, err := os.OpenFile(l.path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"time":"2026-12-`)
	f.Close()
	add("c")
	got, err := l.Load()
	if err != nil || len(got) != 2 || got[0].Name != "c" || got[1].Name != "a\nb" || !got[0].Time.Equal(at) {
		t.Fatalf("got %+v, %v", got, err)
	}
	if info, err := os.Stat(l.path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info.Mode(), err)
	}

	for i := range 100 {
		add(strconv.Itoa(i))
		if info, err := os.Stat(l.path); err != nil || info.Size() > 2200 {
			t.Fatalf("too large: %d, %v", info.Size(), err)
		}
	}
	got, err = l.Load()
	if err != nil || len(got) < 5 {
		t.Fatalf("%d entries, %v", len(got), err)
	}
	for i, e := range got {
		if e.Name != strconv.Itoa(99-i) {
			t.Fatalf("entry %d is %q", i, e.Name)
		}
	}
	if info, err := os.Stat(l.path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode after shortening: %v, %v", info.Mode(), err)
	}
}

func TestLogTogether(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if err := (&Log{path, maxSize}).Add(Entry{Time: time.Now(), Name: "x"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got, err := (&Log{path, maxSize}).Load(); err != nil || len(got) != 50 {
		t.Fatalf("%d entries, %v", len(got), err)
	}
}
