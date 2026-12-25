package devices

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/paolomainardi/birdcp/internal/netbird"
)

func snapshot() *Snapshot {
	return &Snapshot{
		Owner:         "ada@example.com",
		UserID:        "u1",
		ManagementURL: "https://api.netbird.io:443",
		CreatedAt:     time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Devices: []Device{
			{Name: "laptop", IP: netip.MustParseAddr("100.90.1.2"), OS: "darwin"},
			{Name: "desktop", IP: netip.MustParseAddr("100.90.1.3"), OS: "linux"},
		},
	}
}

func TestSaveLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "devices.json")
	if err := snapshot().Save(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if d := got.Find("DESKTOP"); len(d) != 1 || d[0].IP != netip.MustParseAddr("100.90.1.3") {
		t.Fatalf("Find = %+v", d)
	}
	if _, ok := got.ByIP(netip.MustParseAddr("100.90.1.9")); ok {
		t.Fatal("unknown address found")
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "none.json")); !errors.Is(err, ErrNoSnapshot) {
		t.Fatalf("err = %v", err)
	}
}

func TestVerify(t *testing.T) {
	s := snapshot()
	desktop := s.Find("desktop")[0]
	status := func(mgmt, fqdn string) *netbird.Status {
		st := &netbird.Status{IP: "100.90.1.2/16"}
		st.Management.URL, st.Management.Connected = mgmt, true
		st.Peers.Details = []netbird.Peer{{FQDN: fqdn, IP: "100.90.1.3", Status: "Connected"}}
		return st
	}
	if err := s.Verify(status("https://api.netbird.io:443/", "desktop.netbird.cloud"), desktop); err != nil {
		t.Fatalf("Verify = %v", err)
	}
	if err := s.Verify(status("https://other.example:443", "desktop.netbird.cloud"), desktop); err == nil {
		t.Fatal("other network accepted")
	}
	if err := s.Verify(status("https://api.netbird.io:443", "someone-else.netbird.cloud"), desktop); err == nil {
		t.Fatal("renamed peer accepted")
	}
	if err := s.Verify(&netbird.Status{Management: status("https://api.netbird.io:443", "x").Management}, desktop); err == nil {
		t.Fatal("unreachable peer accepted")
	}
}

func TestFind(t *testing.T) {
	s := &Snapshot{Devices: []Device{{Name: "mac", IP: netip.MustParseAddr("100.90.1.7")}, {Name: "mac-work"}, {Name: "arch-p620"}}}
	for name, want := range map[string]int{"mac": 1, "MAC": 1, "ma": 2, "work": 1, "p620": 1, "100.90.1.7": 1, "100.90.1.8": 0, "x": 0, "": 0} {
		if got := s.Find(name); len(got) != want {
			t.Errorf("Find(%q) = %v, want %d", name, got, want)
		}
	}
}

func TestVerifyNeedsTheManagementServer(t *testing.T) {
	s := snapshot()
	st := &netbird.Status{IP: "100.90.1.2/16"}
	st.Management.URL = s.ManagementURL
	st.Peers.Details = []netbird.Peer{{FQDN: "desktop.nb.example", IP: "100.90.1.3"}}
	if err := s.Verify(st, s.Find("desktop")[0]); err == nil {
		t.Fatal("accepted while the management server is away")
	}
}
