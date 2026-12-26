package main

import (
	"strings"
	"testing"

	"github.com/paolomainardi/birdcp/internal/syncing"
	"github.com/paolomainardi/birdcp/internal/ui"
)

func TestOneWayIsShown(t *testing.T) {
	setup(t)
	saveSync(t, func(st *syncing.State) {
		r := syncRequest("000000000001", "photos", "desktop")
		r.OneWay = true
		st.Requests = []syncing.Request{r}
	})
	for args, want := range map[string]string{"list": "one way, from desktop", "list -json": `"mode": "receive-only"`} {
		if out, err := syncOut(t, strings.Fields(args)...); err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: missing %q in (%v):\n%s", args, want, err, out)
		}
	}
	var out strings.Builder
	printSyncRows(ui.New(&out), []syncing.Status{
		{Folder: "/h/photos", Device: "desktop", State: syncing.InSync, Mode: syncing.SendOnly},
		{Folder: "/h/music", Device: "desktop", State: syncing.InSync, Mode: syncing.ReceiveOnly, Changed: 2},
	})
	for _, want := range []string{"in sync, one way to desktop\n", "in sync, one way from desktop, 2 changed here\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestCheckMode(t *testing.T) {
	for _, tc := range []struct {
		mode   syncing.Mode
		oneWay bool
		want   string
	}{
		{"", false, ""},
		{"", true, "birdcp sync stop /h/notes"},
		{syncing.SendOnly, true, ""},
		{syncing.SendOnly, false, "syncs one way"},
		{syncing.ReceiveOnly, true, "one way from desktop"},
		{syncing.ReceiveOnly, false, "one way from desktop"},
	} {
		err := checkMode(syncing.Folder{Path: "/h/notes", Mode: tc.mode, Peers: []syncing.Peer{{Device: "desktop"}}}, tc.oneWay)
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q, one way %v: %v", tc.mode, tc.oneWay, err)
		}
	}
}
