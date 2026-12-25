package main

import (
	"bytes"
	"context"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/paolomainardi/birddrop/internal/devices"
)

// setup installs a fake netbird command and a device list.
func setup(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
cat <<'JSON'
{"daemonStatus":"Connected","netbirdIp":"127.0.0.1/8","management":{"url":"https://nb.example"},
 "peers":{"details":[
  {"fqdn":"desktop.nb.example","netbirdIp":"127.0.0.2","status":"Connected"},
  {"fqdn":"coworker.nb.example","netbirdIp":"127.0.0.3","status":"Connected"},
  {"fqdn":"renamed.nb.example","netbirdIp":"127.0.0.4","status":"Connected"}]}}
JSON
`
	if err := os.WriteFile(filepath.Join(bin, "netbird"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	path, err := devices.DefaultPath()
	if err != nil {
		t.Fatal(err)
	}
	snap := &devices.Snapshot{Owner: "ada@example.com", UserID: "u1", ManagementURL: "https://nb.example", Devices: []devices.Device{
		{Name: "laptop", IP: netip.MustParseAddr("127.0.0.1")},
		{Name: "desktop", IP: netip.MustParseAddr("127.0.0.2")},
		{Name: "tablet", IP: netip.MustParseAddr("127.0.0.4")},
	}}
	if err := snap.Save(path); err != nil {
		t.Fatal(err)
	}
}

func TestAuthorize(t *testing.T) {
	setup(t)
	for addr, want := range map[string]bool{
		"127.0.0.2": true,
		"127.0.0.3": false, // reachable, owned by someone else
		"127.0.0.4": false, // the address now belongs to another peer
		"127.0.0.9": false, // unknown
	} {
		_, err := authorize(t.Context(), netip.MustParseAddr(addr))
		if (err == nil) != want {
			t.Errorf("%s: err = %v", addr, err)
		}
	}
}

func TestDevices(t *testing.T) {
	setup(t)
	var out bytes.Buffer
	if err := run(t.Context(), []string{"devices"}, &out, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"laptop   this device", "desktop  online", "tablet   not reachable"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestSendOnlyToOwnDevices(t *testing.T) {
	setup(t)
	for _, device := range []string{"coworker", "tablet", "laptop"} {
		var out bytes.Buffer
		if err := run(t.Context(), []string{"send", device, "main.go"}, &out, &out); err == nil {
			t.Errorf("sent to %s", device)
		}
	}
}

func TestReceiveStopsCleanly(t *testing.T) {
	setup(t)
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	var log bytes.Buffer
	if err := run(ctx, []string{"receive", "-port", "44199"}, &log, &log); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "127.0.0.1:44199") {
		t.Fatalf("not bound to the NetBird address: %s", log.String())
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"send"}, {"service"}, {"receive", "-port", "0"}} {
		var out bytes.Buffer
		if err := run(t.Context(), args, &out, &out); !errors.Is(err, errUsage) || out.Len() == 0 {
			t.Errorf("%v: err = %v, output %q", args, err, out.String())
		}
	}
}

func TestShortDir(t *testing.T) {
	t.Setenv("HOME", "/home/ada")
	for dir, want := range map[string]string{
		"/home/ada/Downloads": "~/Downloads",
		"/home/ada":           "~",
		"/home/adam/x":        "/home/adam/x",
		"/srv/files":          "/srv/files",
	} {
		if got := shortDir(dir); got != want {
			t.Errorf("shortDir(%q) = %q, want %q", dir, got, want)
		}
	}
}
