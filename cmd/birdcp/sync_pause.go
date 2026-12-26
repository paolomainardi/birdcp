package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/paolomainardi/birdcp/internal/syncing"
	"github.com/paolomainardi/birdcp/internal/ui"
)

// runSyncPause pauses or resumes one folder, or all of them without a name.
func runSyncPause(ctx context.Context, store *syncing.Store, args []string, pause bool, stdout, stderr io.Writer) error {
	command := "resume"
	if pause {
		command = "pause"
	}
	fs := newFlags("sync "+command+" [folder]", stderr)
	args, err := parseMixed(fs, args)
	if err != nil {
		return err
	}
	if len(args) > 1 {
		fs.Usage()
		return errUsage
	}
	st, err := store.Load()
	if err != nil {
		return err
	}
	u := ui.New(stdout)
	if len(args) == 0 && len(st.Folders) == 0 {
		u.Line("No folder is in sync yet.")
		return nil
	}
	id, what, undo := "", "", "birdcp sync resume"
	chosen := st.Folders
	if len(args) == 1 {
		f, err := st.Lookup(args[0])
		if err != nil {
			return err
		}
		id, what, undo = f.ID, u.Bold(ui.Clean(f.Name())), undo+" "+syncing.Quote(f.Path)
		chosen = []syncing.Folder{f}
	}
	if !pause {
		chosen = slices.DeleteFunc(slices.Clone(chosen), func(f syncing.Folder) bool { return !f.Paused })
		if len(chosen) == 0 {
			u.Line("Nothing to resume: this device did not pause " + cmp.Or(what, "any folder") + ".")
			return nil
		}
	}
	what = cmp.Or(what, count(len(chosen), "folder"))
	if err := store.SetPaused(ctx, id, pause); err != nil {
		return err
	}
	if !pause {
		u.OK("Resumed " + what + ". Changes made meanwhile sync now.")
		return nil
	}
	u.OK("Paused " + what + ". Changes wait on both devices.")
	u.Hint("run `" + undo + "` to go on")
	return nil
}

// runSyncLimit shows or changes how fast sync can be.
func runSyncLimit(ctx context.Context, store *syncing.Store, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("sync limit [<speed>|off]\n\nThe speed is in bytes per second, for example 500kB or 5MB.", stderr)
	args, err := parseMixed(fs, args)
	if err != nil {
		return err
	}
	if len(args) > 1 {
		fs.Usage()
		return errUsage
	}
	u := ui.New(stdout)
	if len(args) == 0 {
		st, err := store.Load()
		if err != nil {
			return err
		}
		if st.Limit == 0 {
			u.Line("Sync has no speed limit.")
			u.Hint("run `birdcp sync limit 5MB` to use at most 5 MB per second")
			return nil
		}
		printLimit(u, st.Limit)
		return nil
	}
	limit := int64(0)
	if args[0] != "off" {
		if limit, err = parseSpeed(args[0]); err != nil {
			printError(ui.New(stderr), err)
			return errUsage
		}
	}
	if err := store.SetLimit(ctx, limit); err != nil {
		return err
	}
	if limit == 0 {
		u.OK("Sync has no speed limit now.")
		return nil
	}
	u.OK("Sync sends at most " + ui.Size(limit) + " per second, and receives at most the same.")
	return nil
}

func printLimit(u *ui.UI, limit int64) {
	u.Line("Sync is limited to " + ui.Size(limit) + " per second in each direction.")
	u.Hint("run `birdcp sync limit off` to remove the limit")
}

var speed = regexp.MustCompile(`^([0-9]{1,6}(?:\.[0-9]{1,3})?)([kmg])b?(?:/s)?$`)

// parseSpeed reads bytes per second, with the units birdcp prints.
func parseSpeed(text string) (int64, error) {
	m := speed.FindStringSubmatch(strings.ToLower(text))
	if m == nil {
		return 0, fmt.Errorf("%q is not a speed in bytes per second: run `birdcp sync limit 5MB`, for example, or `birdcp sync limit off`", text)
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, err
	}
	n *= map[string]float64{"k": 1e3, "m": 1e6, "g": 1e9}[m[2]]
	// Below 1024 bytes, Syncthing would have no limit at all.
	if n < 10e3 {
		return 0, errors.New("the slowest limit is 10kB per second: run `birdcp sync pause` to stop for a while")
	}
	return int64(n), nil
}
