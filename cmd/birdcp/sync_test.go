package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/syncing"
)

const testSyncthingID = "BBBBBBB-BBBBBBB-BBBBBBB-BBBBBBB-BBBBBBB-BBBBBBB-BBBBBBB-BBBBBBB"

func syncOut(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(t.Context(), append([]string{"sync"}, args...), &out, &out)
	return out.String(), err
}

func saveSync(t *testing.T, change func(*syncing.State)) {
	t.Helper()
	store, err := syncing.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(st *syncing.State) error { change(st); return nil }); err != nil {
		t.Fatal(err)
	}
}

func syncRequest(id, name, device string) syncing.Request {
	return syncing.Request{ID: id, Name: name, Dir: name, Files: 2, Size: 1500, From: syncing.Peer{Device: device, SyncthingID: testSyncthingID}}
}

func TestSyncWithoutTerminal(t *testing.T) {
	setup(t)
	home := os.Getenv("HOME")
	if out, err := syncOut(t); err != nil || !strings.Contains(out, "No folder is in sync yet") {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(home, "work"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "work", "a"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	saveSync(t, func(st *syncing.State) {
		st.Requests = []syncing.Request{syncRequest("000000000001", "notes", "desktop"), syncRequest("000000000002", "work", "tablet")}
	})
	out, err := syncOut(t)
	for _, want := range []string{"notes  from desktop  2 files, 1.5 kB  → ~/notes", "→ ~/work  already has files", "birdcp sync accept"} {
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("missing %q in (%v):\n%s", want, err, out)
		}
	}
	if list, err := syncOut(t, "list"); err != nil || list != out {
		t.Errorf("list is not the same (%v):\n%s", err, list)
	}
	out, err = syncOut(t, "list", "-json")
	for _, want := range []string{`"folders": []`, `"folderHasFiles": true`, `"from": "desktop"`} {
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("missing %q in (%v):\n%s", want, err, out)
		}
	}
	if out, err := syncOut(t, "decline", "notes"); err != nil || !strings.Contains(out, "Declined notes from desktop") {
		t.Errorf("%v\n%s", err, out)
	}
	if out, _ := syncOut(t); strings.Contains(out, "notes") {
		t.Errorf("still there:\n%s", out)
	}
}

func TestSyncMistakes(t *testing.T) {
	setup(t)
	for want, args := range map[string][]string{
		"the device is missing":            {"notes"},
		"none of your devices is \"gone\"": {"list", "gone:"}, // a folder called "list"
		"the folder is missing":            {"desktop:"},
		"sync -one-way notes <device>:":    {"-one-way", "notes"},
		"none of your devices is \"nope\"": {"notes", "nope:"},
		"is not in sync":                   {"stop", "notes"},
		"no request is called":             {"decline", "notes"},
	} {
		var out bytes.Buffer
		err := run(t.Context(), append([]string{"sync"}, args...), &out, &out)
		text := out.String()
		if err != nil {
			text += err.Error()
		}
		if err == nil || !strings.Contains(text, want) {
			t.Errorf("%v: missing %q in (%v):\n%s", args, want, err, text)
		}
	}
}

func TestParseChoice(t *testing.T) {
	list := []offer{{target: "a"}, {target: "b"}, {target: "c"}}
	for answer, want := range map[string]int{"": 0, "none": 0, "all": 3, "1 3": 2, "2,3": 2, "2 2": 1, "4": -1, "x": -1, "y": -1, "0": -1} {
		got, ok := parseChoice(answer, list)
		if !ok {
			got = nil
		}
		if n := len(got); ok != (want >= 0) || ok && n != want {
			t.Errorf("%q: %d, %v", answer, n, ok)
		}
	}
	if got, ok := parseChoice("y", list[:1]); !ok || len(got) != 1 {
		t.Error("yes does not accept the only request")
	}
}

func TestPickOffer(t *testing.T) {
	list := []offer{{Request: syncRequest("1", "notes", "desktop")}, {Request: syncRequest("2", "notes", "tablet")}, {Request: syncRequest("3", "work", "tablet")}}
	if _, err := pickOffer(list, "notes"); err == nil || !strings.Contains(err.Error(), "-from") {
		t.Errorf("err = %v", err)
	}
	if one, err := pickOffer(list, "work/"); err != nil || one.ID != "3" {
		t.Errorf("%+v, %v", one, err)
	}
}

func TestCompleteSync(t *testing.T) {
	setup(t)
	saveSync(t, func(st *syncing.State) {
		st.Requests = []syncing.Request{syncRequest("000000000001", "notes", "desktop")}
		st.Folders = []syncing.Folder{{ID: "x", Path: "/h/work", Peers: []syncing.Peer{{Device: "desktop"}}}}
	})
	list := func() []devices.Device { return []devices.Device{{Name: "desktop"}} }
	for want, args := range map[string][]string{
		"accept\tAccept a folder that another device wants to sync.":                               {"sync", ""},
		"-json\tprint the state as JSON, for scripts and agents": {"sync", "list", "-"},
		"notes\tfrom desktop":                                    {"sync", "accept", ""},
		"/h/work\tin sync with desktop":                          {"sync", "stop", ""},
		"desktop\t":                                              {"sync", "accept", "-from", ""},
		"desktop:\t":                                             {"sync", "folder", ""},
		completeFiles:                                            {"sync", "accept", "notes", ""},
	} {
		if got := candidates(args, list); !slices.Contains(got, want) {
			t.Errorf("%q: missing %q in %q", args, want, got)
		}
	}
}

func TestCancelledRequestsGoAway(t *testing.T) {
	setup(t)
	old := time.Now().Add(-time.Hour)
	saveSync(t, func(st *syncing.State) {
		for i, device := range []string{"cancelled", "wanted", "offline", "new"} {
			r := syncRequest(fmt.Sprintf("%012d", i), device, device)
			if r.At = old; device == "new" {
				r.At = time.Now()
			}
			st.Requests = append(st.Requests, r)
		}
	})
	store, err := syncing.DefaultStore()
	if err != nil {
		t.Fatal(err)
	}
	st, err := currentRequests(t.Context(), store, func(_ context.Context, device, _ string) (syncing.Answer, error) {
		switch device {
		case "wanted":
			return syncing.Answer{State: syncing.Accepted}, nil
		case "offline":
			return syncing.Answer{}, errors.New("offline")
		}
		return syncing.Answer{State: syncing.Unknown}, nil
	})
	var left []string
	for _, r := range st.Requests {
		left = append(left, r.Name)
	}
	if err != nil || !slices.Equal(left, []string{"wanted", "offline", "new"}) {
		t.Errorf("%v, %v", left, err)
	}
}
