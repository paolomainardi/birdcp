package bind

import "syscall"

func tied(fd int, v6 bool) (int, error) {
	if v6 {
		return syscall.GetsockoptInt(fd, syscall.IPPROTO_IPV6, ipv6BoundIf)
	}
	return syscall.GetsockoptInt(fd, syscall.IPPROTO_IP, ipBoundIf)
}
