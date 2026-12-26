package bind

import (
	"errors"
	"net"
	"net/netip"
	"testing"
)

func TestLoopback(t *testing.T) {
	lo := netip.MustParseAddr("127.0.0.1")
	l, err := (&net.ListenConfig{Control: To(lo)}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	conn, err := (&net.Dialer{Control: To(lo)}).DialContext(t.Context(), "tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

// TestInterfaceIsSet reads the limit back from the socket.
func TestInterfaceIsSet(t *testing.T) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range addrs {
		p, err := netip.ParsePrefix(a.String())
		if err != nil || p.Addr().IsLinkLocalUnicast() {
			continue
		}
		addr := p.Addr()
		want, err := withAddr(addr)
		if err != nil {
			t.Fatal(err)
		}
		l, err := (&net.ListenConfig{Control: To(addr)}).Listen(t.Context(), "tcp", netip.AddrPortFrom(addr, 0).String())
		if err != nil {
			t.Fatalf("%s: %v", addr, err)
		}
		raw, err := l.(*net.TCPListener).SyscallConn()
		if err != nil {
			t.Fatal(err)
		}
		var got int
		if err := raw.Control(func(fd uintptr) { got, err = tied(int(fd), addr.Is6()) }); err != nil {
			t.Fatal(err)
		}
		if err != nil || got != want.Index {
			t.Errorf("%s: tied to %d, want %s (%d), %v", addr, got, want.Name, want.Index, err)
		}
		l.Close()
	}
}

func TestAddressIsGone(t *testing.T) {
	d := net.Dialer{Control: To(netip.MustParseAddr("192.0.2.1"))}
	if _, err := d.DialContext(t.Context(), "tcp", "127.0.0.1:1"); !errors.Is(err, ErrNoInterface) {
		t.Errorf("err = %v", err)
	}
}
