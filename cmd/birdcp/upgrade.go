package main

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/paolomainardi/birdcp/internal/ui"
	"github.com/paolomainardi/birdcp/internal/update"
)

// announceUpdate adds a line about a newer release, for people only: a script
// or an agent does not get it.
func announceUpdate(ctx context.Context, stdout, stderr io.Writer) {
	u := ui.New(stderr)
	if !u.Live || !ui.New(stdout).Live || ctx.Err() != nil {
		return
	}
	path, err := update.DefaultPath()
	if err != nil {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	release, installer, ok := update.Available(path, buildVersion(), func() update.Installer {
		return update.FindInstaller(ctx, exe, version == "")
	})
	if !ok {
		return
	}
	u.Line()
	u.Line("birdcp ", u.Bold(release.Version), " is available ", u.Dim("(you have "+buildVersion()+")"))
	if installer.Command == "" {
		u.Hint("see " + update.DownloadPage)
		return
	}
	u.Hint("run `" + installer.Command + "`")
}

// upgraded waits until another birdcp takes the place of the one at path, and
// nothing is being received. It returns false when ctx is done.
func upgraded(ctx context.Context, path string, every time.Duration, idle func() bool) bool {
	started, err := os.Stat(path)
	if err != nil {
		return false
	}
	var seen os.FileInfo
	for {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(every):
		}
		now, err := os.Stat(path)
		if err != nil || sameFile(started, now) {
			seen = nil // not there yet, or put back
			continue
		}
		// Twice the same: the new file is complete.
		if seen != nil && sameFile(seen, now) && idle() {
			return true
		}
		seen = now
	}
}

func sameFile(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}
