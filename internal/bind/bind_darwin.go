package bind

import (
	"net"
	"syscall"
)

// From netinet/in.h and netinet6/in6.h. The syscall package does not have them.
const (
	ipBoundIf   = 25
	ipv6BoundIf = 125
)

func tie(fd int, i net.Interface, v6 bool) error {
	if v6 {
		return syscall.SetsockoptInt(fd, syscall.IPPROTO_IPV6, ipv6BoundIf, i.Index)
	}
	return syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, ipBoundIf, i.Index)
}
