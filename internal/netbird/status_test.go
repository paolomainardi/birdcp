package netbird

import (
	"errors"
	"net/netip"
	"testing"
)

const sample = `{
  "daemonStatus": "Connected",
  "fqdn": "laptop.netbird.cloud",
  "netbirdIp": "100.90.1.2/16",
  "management": {"url": "https://api.netbird.io:443", "connected": true},
  "peers": {"total": 2, "details": [
    {"fqdn": "Desktop.netbird.cloud", "netbirdIp": "100.90.1.3", "status": "Connected"},
    {"fqdn": "server.netbird.cloud", "netbirdIp": "100.90.1.4", "status": "Idle"}
  ]}
}`

func TestParse(t *testing.T) {
	s, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	local, err := s.LocalAddr()
	if err != nil || local != netip.MustParseAddr("100.90.1.2") {
		t.Fatalf("LocalAddr = %v, %v", local, err)
	}
	p, ok := s.Peer(netip.MustParseAddr("100.90.1.3"))
	if !ok || p.Label() != "desktop" || !p.Connected() {
		t.Fatalf("Peer = %+v, %v", p, ok)
	}
	if _, ok := s.Peer(netip.MustParseAddr("100.90.1.9")); ok {
		t.Fatal("unknown peer found")
	}
}

func TestParseNotConnected(t *testing.T) {
	_, err := Parse([]byte(`{"daemonStatus":"NeedsLogin","netbirdIp":""}`))
	if !errors.Is(err, ErrNotConnected) {
		t.Fatalf("err = %v", err)
	}
}

func TestParseBadAddress(t *testing.T) {
	if _, err := Parse([]byte(`{"daemonStatus":"Connected","netbirdIp":"nope"}`)); err == nil {
		t.Fatal("want error")
	}
}
