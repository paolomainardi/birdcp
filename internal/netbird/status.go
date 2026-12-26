// Package netbird reads the state of the local NetBird client.
package netbird

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
)

// Status is the part of `netbird status --json` that birdcp uses.
type Status struct {
	DaemonStatus string `json:"daemonStatus"`
	FQDN         string `json:"fqdn"`
	// IP is the local interface address with its prefix, for example 100.64.0.1/16.
	IP         string `json:"netbirdIp"`
	Management struct {
		URL       string `json:"url"`
		Connected bool   `json:"connected"`
	} `json:"management"`
	Peers struct {
		Details []Peer `json:"details"`
	} `json:"peers"`
}

// Peer is one device the local client can reach.
type Peer struct {
	FQDN   string `json:"fqdn"`
	IP     string `json:"netbirdIp"`
	Status string `json:"status"`
}

var (
	// ErrNotConnected means the NetBird client is not connected.
	ErrNotConnected = errors.New("NetBird is not connected: run `netbird up`")
	errNotInstalled = errors.New("the netbird command is not installed or not in PATH: see https://docs.netbird.io/get-started/install")
)

// Installed checks that there is a netbird command.
func Installed() error {
	if _, err := exec.LookPath("netbird"); err != nil {
		return errNotInstalled
	}
	return nil
}

// Read runs `netbird status --json` and parses its output.
func Read(ctx context.Context) (*Status, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "netbird", "status", "--json")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return nil, errNotInstalled
		}
		return nil, fmt.Errorf("netbird status: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return Parse(stdout.Bytes())
}

// Parse decodes the output of `netbird status --json`.
func Parse(data []byte) (*Status, error) {
	var s Status
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("unexpected netbird status output: %w", err)
	}
	if !strings.EqualFold(s.DaemonStatus, "Connected") {
		return nil, ErrNotConnected
	}
	if _, err := s.LocalAddr(); err != nil {
		return nil, err
	}
	return &s, nil
}

// LocalAddr is the address of this device on the NetBird network.
func (s *Status) LocalAddr() (netip.Addr, error) {
	p, err := netip.ParsePrefix(s.IP)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("netbird status has no valid local address %q", s.IP)
	}
	return p.Addr().Unmap(), nil
}

// Peer returns the peer with the given address.
func (s *Status) Peer(addr netip.Addr) (Peer, bool) {
	for _, p := range s.Peers.Details {
		if a, err := netip.ParseAddr(p.IP); err == nil && a.Unmap() == addr {
			return p, true
		}
	}
	return Peer{}, false
}

// Label is the short name of the peer, for example "laptop".
func (p Peer) Label() string { return Label(p.FQDN) }

// Label is the first label of a DNS name, in lower case.
func Label(fqdn string) string {
	label, _, _ := strings.Cut(fqdn, ".")
	return strings.ToLower(label)
}

// Connected reports whether the peer is connected right now.
func (p Peer) Connected() bool {
	return strings.EqualFold(p.Status, "Connected")
}
