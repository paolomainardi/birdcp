package main

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/netbird"
	"github.com/paolomainardi/birdcp/internal/syncing"
	"github.com/paolomainardi/birdcp/internal/ui"
)

// statusReport is what this device has of what birdcp needs.
type statusReport struct {
	// Ready means it can send and receive files.
	Ready    bool `json:"ready"`
	SignedIn bool `json:"signedIn"`
	// Owner, Devices and ListFrom come from the last sign-in.
	Owner     string    `json:"owner,omitempty"`
	Devices   int       `json:"devices"`
	ListFrom  time.Time `json:"listFrom,omitzero"`
	NetBird   bool      `json:"netbird"`
	Receiving bool      `json:"receiving"`
	Folders   int       `json:"folders"`
	InSync    int       `json:"foldersInSync"`
	Requests  int       `json:"syncRequests"`
	Fixes     []string  `json:"fixes"`

	signIn, connection error
}

func runStatus(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := newFlags("status [-json] [-port <port>]", stderr)
	port := portFlag(fs)
	asJSON := fs.Bool("json", false, "print the state as JSON, for scripts and agents")
	if err := parse(fs, args, 0, 0); err != nil {
		return err
	}
	r, err := readReport(ctx, *port)
	if err != nil {
		return err
	}
	if *asJSON {
		if err := json.MarshalWrite(stdout, r, jsontext.WithIndent("  ")); err != nil {
			return err
		}
		fmt.Fprintln(stdout)
	} else {
		r.print(ui.New(stdout))
		announceUpdate(ctx, stdout, stderr)
	}
	if !r.Ready {
		return errFailed
	}
	return nil
}

func readReport(ctx context.Context, port uint16) (*statusReport, error) {
	r := &statusReport{Fixes: []string{}}
	fix := func(err error) error {
		if _, hint, ok := splitHint(err); ok {
			r.Fixes = append(r.Fixes, hint)
		}
		return err
	}
	st, err := readStatus(ctx)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.NetBird, r.connection = err == nil, fix(err)

	snap, err := loadSnapshot()
	if err == nil {
		r.Owner, r.Devices, r.ListFrom = snap.Owner, len(snap.Devices), snap.CreatedAt
		if r.NetBird {
			err = checkSignIn(snap, st)
		}
	}
	r.SignedIn, r.signIn = err == nil, fix(err)

	if r.NetBird {
		local, err := st.LocalAddr()
		if err != nil {
			return nil, err
		}
		if r.Receiving = probe(ctx, netip.AddrPortFrom(local, port)) == nil; !r.Receiving {
			r.Fixes = append(r.Fixes, "run `birdcp service install`")
		}
	}

	store, err := syncing.DefaultStore()
	if err != nil {
		return nil, err
	}
	saved, err := store.Load()
	if err != nil {
		return nil, err
	}
	rows, _, err := store.Status(ctx, newAsker().state, nil)
	if err != nil {
		return nil, err
	}
	bad := map[string]bool{}
	for _, row := range rows {
		if row.State != syncing.InSync {
			bad[row.ID] = true
		}
	}
	r.Folders, r.InSync, r.Requests = len(saved.Folders), len(saved.Folders)-len(bad), len(saved.Requests)
	r.Ready = r.NetBird && r.SignedIn && r.Receiving
	return r, nil
}

// checkSignIn makes sure that the saved list is for this network and device.
func checkSignIn(snap *devices.Snapshot, st *netbird.Status) error {
	local, err := st.LocalAddr()
	if err != nil {
		return err
	}
	if !snap.SameNetwork(st) {
		return errors.New("signed in to another NetBird network: run `birdcp login`")
	}
	if _, ok := snap.ByIP(local); !ok {
		return errors.New("the saved list does not have this device: run `birdcp login`")
	}
	return nil
}

func (r *statusReport) print(u *ui.UI) {
	switch {
	case r.SignedIn:
		u.OK("Signed in as " + u.Bold(ui.Clean(r.Owner)) + u.Dim("    "+count(r.Devices, "device")+", list from "+daysAgo(r.ListFrom, time.Now())))
	case errors.Is(r.signIn, devices.ErrNoSnapshot):
		u.Fail("Not signed in")
		u.Hint("run `birdcp login`")
	default:
		printError(u, r.signIn)
	}
	if !r.NetBird {
		printError(u, r.connection)
		return // the rest cannot be seen without it
	}
	u.OK("NetBird is connected")
	if r.Receiving {
		u.OK("Receiving in the background")
	} else {
		u.Fail("Not receiving files")
		u.Hint("run `birdcp service install`")
	}
	switch {
	case r.Folders > 0 && r.InSync == r.Folders:
		u.OK(count(r.Folders, "folder") + " in sync")
	case r.Folders > 0:
		u.Warn(fmt.Sprintf("%d of %s in sync", r.InSync, count(r.Folders, "folder")))
		u.Hint("run `birdcp sync`")
	}
	if r.Requests > 0 {
		u.Warn(count(r.Requests, "sync request") + " waiting for you")
		u.Hint("run `birdcp sync accept`")
	}
}

func daysAgo(t, now time.Time) string {
	day := func(t time.Time) time.Time {
		y, m, d := t.Local().Date()
		return time.Date(y, m, d, 12, 0, 0, 0, time.UTC)
	}
	switch n := int(day(now).Sub(day(t)).Hours() / 24); {
	case n <= 0:
		return "today"
	case n == 1:
		return "yesterday"
	default:
		return fmt.Sprintf("%d days ago", n)
	}
}

// stoppedLogin says what Ctrl+C leaves behind.
func stoppedLogin(before *devices.Snapshot) error {
	if before == nil {
		return errors.New("stopped, you are not signed in on this device: run `birdcp login`")
	}
	return errors.New("stopped, your earlier sign-in still works: run `birdcp status`")
}
