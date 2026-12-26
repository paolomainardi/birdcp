// Package bind ties connections to one network interface, so that they cannot
// leave through another one when the routes of the system change.
package bind

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"syscall"
)

// ErrNoInterface means that no interface has the address any more.
var ErrNoInterface = errors.New("no network interface has the address")

// To returns the Control function of a net.Dialer or a net.ListenConfig that
// ties the socket to the interface with the address addr.
func To(addr netip.Addr) func(network, address string, c syscall.RawConn) error {
	return func(_, _ string, c syscall.RawConn) error {
		// Looked up for each socket: NetBird makes a new interface when it restarts.
		i, err := withAddr(addr)
		if err != nil {
			return err
		}
		var set error
		if err := c.Control(func(fd uintptr) { set = tie(int(fd), i, addr.Is6()) }); err != nil {
			return err
		}
		if set != nil {
			return fmt.Errorf("use only the interface %s: %w", i.Name, set)
		}
		return nil
	}
}

// Index is the number of the interface with the address addr. It changes when
// the interface is made again, also with the same name and address.
func Index(addr netip.Addr) (int, error) {
	i, err := withAddr(addr)
	return i.Index, err
}

func withAddr(addr netip.Addr) (net.Interface, error) {
	all, err := net.Interfaces()
	if err != nil {
		return net.Interface{}, err
	}
	var found []net.Interface
	for _, i := range all {
		addrs, err := i.Addrs()
		if err != nil {
			continue // it went away
		}
		if slices.ContainsFunc(addrs, func(a net.Addr) bool {
			p, err := netip.ParsePrefix(a.String())
			// The whole of 127.0.0.0/8 works without being assigned.
			return err == nil && (p.Addr().Unmap() == addr || addr.IsLoopback() && p.Contains(addr))
		}) {
			found = append(found, i)
		}
	}
	switch len(found) {
	case 0:
		return net.Interface{}, fmt.Errorf("%w %s", ErrNoInterface, addr)
	case 1:
		return found[0], nil
	}
	// For example two VPNs. Nothing says which one is NetBird.
	return net.Interface{}, fmt.Errorf("the interfaces %s and %s both have the address %s", found[0].Name, found[1].Name, addr)
}
