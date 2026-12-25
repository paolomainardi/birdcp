package main

import (
	"context"
	"errors"
	"io"
	"os"
	"syscall"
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
	release, ok := update.Available(path, buildVersion())
	if !ok {
		return
	}
	u.Line()
	u.Line("birdcp ", u.Bold(release), " is available ", u.Dim("(you have "+buildVersion()+")"))
	u.Hint(update.HowTo(ctx, version == ""))
}

// errUpgraded is why the receiver stops when a new birdcp is installed.
var errUpgraded = errors.New("upgraded")

// upgradeEvery is how often the receiver looks for a new birdcp file, and how
// long nothing must have been received before it switches.
const upgradeEvery = time.Minute

// untilUpgraded returns a context that ends with errUpgraded when another
// birdcp takes the place of the one at path and idle is true.
func untilUpgraded(ctx context.Context, path string, idle func() bool) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancelCause(ctx)
	go func() {
		started, err := os.Stat(path)
		if err != nil {
			return
		}
		var seen os.FileInfo
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(upgradeEvery):
			}
			now, err := os.Stat(path)
			if err != nil || sameFile(started, now) {
				seen = nil // not there yet, or put back
				continue
			}
			// Twice the same: the new file is complete.
			if seen != nil && sameFile(seen, now) && idle() {
				cancel(errUpgraded)
				return
			}
			seen = now
		}
	}()
	return ctx, func() { cancel(nil) }
}

func sameFile(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// restart replaces this process with the birdcp at path. The process stays the
// same for systemd and launchd, so it works with any service definition.
func restart(path string) error {
	//nolint:gosec // the same path and arguments this process was started with
	return syscall.Exec(path, append([]string{path}, os.Args[1:]...), os.Environ())
}
