package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestUntilUpgraded(t *testing.T) {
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
		var idle atomic.Bool
		ctx, stop := untilUpgraded(t.Context(), path, idle.Load)
		defer stop()
		after := func(checks time.Duration, want error, when string) {
			t.Helper()
			time.Sleep(checks * upgradeEvery)
			synctest.Wait()
			if got := context.Cause(ctx); !errors.Is(got, want) {
				t.Fatalf("%s: %v", when, got)
			}
		}
		after(3, nil, "nothing changed")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		after(3, nil, "the file is away")
		put("new version")
		after(5, nil, "a file is being received")
		idle.Store(true)
		after(1, errUpgraded, "idle again")
	})
}
