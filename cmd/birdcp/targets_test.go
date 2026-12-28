package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/paolomainardi/birdcp/internal/clipboard"
	"github.com/paolomainardi/birdcp/internal/devices"
	"github.com/paolomainardi/birdcp/internal/inbox"
	"github.com/paolomainardi/birdcp/internal/netbird"
	"github.com/paolomainardi/birdcp/internal/receive"
)

const testPort = "44198"

// setupTwo makes desktop and renamed usable, and adds a phone.
func setupTwo(t *testing.T) {
	t.Helper()
	setup(t)
	path, err := devices.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	snap := &devices.Snapshot{ManagementURL: "https://nb.example", Devices: []devices.Device{
		{Name: "laptop", IP: netip.MustParseAddr("127.0.0.1")},
		{Name: "desktop", IP: netip.MustParseAddr("127.0.0.2")},
		{Name: "coworker", IP: netip.MustParseAddr("127.0.0.3"), OS: "iOS 18.1"},
		{Name: "renamed", IP: netip.MustParseAddr("127.0.0.4")},
	}}
	if err := snap.Save(path); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	for name, body := range map[string]string{"a.txt": "aa", "b.txt": "bb"} {
		if err := os.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func noSession(context.Context, clipboard.Content) error { return clipboard.ErrNoSession }

// listen starts a receiver and returns its inbox.
func listen(t *testing.T, addr string) string {
	t.Helper()
	dir := t.TempDir()
	in, err := inbox.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close() })
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", net.JoinHostPort(addr, testPort))
	if err != nil {
		t.Skipf("no second loopback address: %v", err)
	}
	s := &receive.Server{Inbox: in, Dir: "~/inbox", Log: slog.New(slog.DiscardHandler), Clipboard: noSession, Authorize: func(_ context.Context, a netip.Addr) (devices.Device, error) {
		return devices.Device{Name: "laptop", IP: a}, nil
	}}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.Serve(ctx, l)
	}()
	t.Cleanup(func() { cancel(); <-done })
	return dir
}

func received(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return strings.Join(names, " ")
}

func TestSplitTargets(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"odd:", "all:"} {
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ args, paths, names, problem string }{
		{args: "a desktop:", paths: "a", names: "desktop"},
		{args: "a b desktop: laptop:", paths: "a b", names: "desktop laptop"},
		{args: "./odd: desktop:", paths: "./odd:", names: "desktop"},
		{args: "a odd: desktop:", problem: `"./odd:"`},
		{args: "odd: desktop:", problem: `"./odd:"`},
		{args: "a odd:", paths: "a", names: "odd"},
		{args: "a all:", problem: `"./all:"`}, // as "birdcp *" writes it
		{args: "desktop: laptop:", problem: "birdcp <file> desktop: laptop:"},
		{args: "a desktop: :", problem: "name is missing"},
		{args: "./odd:", problem: "the device is missing"},
		{args: "a ./none:", problem: "is not a device"},
		{args: "a desktop: laptop:dir", problem: "birdcp <file> laptop:"},
	} {
		paths, names, err := splitTargets(strings.Fields(tc.args))
		if tc.problem != "" {
			if err == nil || !strings.Contains(err.Error(), tc.problem) {
				t.Errorf("%s: err = %v, want %q", tc.args, err, tc.problem)
			}
			continue
		}
		if err != nil || strings.Join(paths, " ") != tc.paths || strings.Join(names, " ") != tc.names {
			t.Errorf("%s: %q, %q, %v", tc.args, paths, names, err)
		}
	}
}

func TestSendToSeveral(t *testing.T) {
	setupTwo(t)
	desktop, renamed := listen(t, "127.0.0.2"), listen(t, "127.0.0.4")
	var out bytes.Buffer
	// Two names for one device send once.
	if err := run(t.Context(), []string{"-port", testPort, "a.txt", "b.txt", "desktop:", "desk:", "renamed:"}, &out, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if a, b := received(t, desktop), received(t, renamed); a != "a.txt b.txt" || b != a {
		t.Errorf("received %q and %q", a, b)
	}
	if !strings.HasSuffix(out.String(), "✓ Sent to 2 devices\n") {
		t.Error(out.String())
	}
}

func TestOneDeviceFails(t *testing.T) {
	setupTwo(t)
	renamed := listen(t, "127.0.0.4")
	var out bytes.Buffer
	err := run(t.Context(), []string{"-port", testPort, "a.txt", "b.txt", "desktop:", "renamed:"}, &out, &out)
	if !errors.Is(err, errFailed) || received(t, renamed) != "a.txt b.txt" {
		t.Errorf("err = %v, received %q", err, received(t, renamed))
	}
	for _, want := range []string{"✗ b.txt  not sent", "1 of 2 devices did not get everything: desktop\n", "to desktop: only\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestSendToAll(t *testing.T) {
	setupTwo(t)
	renamed := listen(t, "127.0.0.4")
	var out bytes.Buffer
	if err := run(t.Context(), []string{"-port", testPort, "a.txt", "all:"}, &out, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if received(t, renamed) != "a.txt" {
		t.Error("not received")
	}
	for _, want := range []string{"Skipped desktop: online, birdcp is not running", "Skipped coworker: phones"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "laptop") {
		t.Errorf("names this device:\n%s", out.String())
	}
}

func TestAllWithNobodyReady(t *testing.T) {
	setupTwo(t)
	err := run(t.Context(), []string{"-port", testPort, "a.txt", "all:"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "none of your other devices is ready") {
		t.Errorf("err = %v", err)
	}
}

// A device that is really called "all" is not every device.
func TestDeviceCalledAll(t *testing.T) {
	setupTwo(t)
	snap, st, err := state(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	snap.Devices[1].Name = "all"
	i := slices.IndexFunc(st.Peers.Details, func(p netbird.Peer) bool { return p.IP == "127.0.0.2" })
	st.Peers.Details[i].FQDN = "all.nb.example"
	to, _, err := findTargets(t.Context(), snap, st, []string{"all"}, receive.DefaultPort)
	if err != nil || len(to) != 1 || to[0].name != "all" {
		t.Errorf("%+v, %v", to, err)
	}
}

// A mistake in one device sends nothing to the others.
func TestMistakeSendsNothing(t *testing.T) {
	setupTwo(t)
	desktop := listen(t, "127.0.0.2")
	if err := os.WriteFile("notes:", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		"a.txt desktop: nope:":           `"nope"`,
		"a.txt desktop: laptop:":         "is this device",
		"a.txt notes: desktop:":          `"./notes:"`,
		"a.txt renamed: b.txt desktop:":  "after the files",
		"a.txt typo: b.txt desktop:":     "after the files",
		"a.txt all: b.txt desktop:":      "after the files",
		"a.txt renamed:/tmp desktop:":    "chooses where files land",
		"a.txt desktop: renamed:new.txt": "chooses where files land",
	} {
		var out bytes.Buffer
		err := run(t.Context(), append([]string{"-port", testPort}, strings.Fields(args)...), &out, &out)
		if err == nil || !strings.Contains(out.String()+err.Error(), want) {
			t.Errorf("%s: %v\n%s", args, err, out.String())
		}
	}
	if got := received(t, desktop); got != "" {
		t.Errorf("sent %q", got)
	}
}

// A device that goes away during a folder does not hold the next one.
func TestDeviceGoesAwayDuringFolder(t *testing.T) {
	setupTwo(t)
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.2", testPort))
	if err != nil {
		t.Skipf("no second loopback address: %v", err)
	}
	renamed := listen(t, "127.0.0.4")
	// It makes the folder, and is gone afterwards.
	srv := &http.Server{ReadHeaderTimeout: time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		l.Close()
		w.Header().Set("Connection", "close")
		_, _ = w.Write([]byte(`{"name":"trip","dir":"~/inbox"}`))
	})
	go func() { _ = srv.Serve(l) }()
	defer srv.Close()
	if err := os.Mkdir("trip", 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 200 {
		if err := os.WriteFile(filepath.Join("trip", strconv.Itoa(i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	err = run(t.Context(), []string{"-r", "-port", testPort, "trip", "a.txt", "desktop:", "renamed:"}, &out, &out)
	if !errors.Is(err, errFailed) || received(t, renamed) != "a.txt trip" {
		t.Errorf("err = %v, received %q", err, received(t, renamed))
	}
	if n := strings.Count(out.String(), "is not running"); n != 1 || !strings.Contains(out.String(), "a.txt  not sent") {
		t.Errorf("%d problems:\n%s", n, out.String())
	}
}
