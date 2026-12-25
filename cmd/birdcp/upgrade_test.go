package main

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestUpgraded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "birdcp")
	put := func(content string) {
		t.Helper()
		// A package manager renames the new file over the old one.
		if err := os.WriteFile(path+".new", []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".new", path); err != nil {
			t.Fatal(err)
		}
	}
	synctest.Test(t, func(t *testing.T) {
		put("old")
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var idle, done atomic.Bool
		go func() { done.Store(upgraded(ctx, path, time.Second, idle.Load)) }()
		after := func(d time.Duration, want bool, when string) {
			t.Helper()
			time.Sleep(d)
			synctest.Wait()
			if done.Load() != want {
				t.Fatalf("%s: upgraded = %v", when, done.Load())
			}
		}
		after(3500*time.Millisecond, false, "nothing changed")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		after(3*time.Second, false, "the file is away")
		put("new version")
		after(5*time.Second, false, "a file is being received")
		idle.Store(true)
		after(time.Second, true, "idle again")
	})
}
