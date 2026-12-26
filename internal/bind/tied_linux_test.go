package bind

import "syscall"

func tied(fd int, _ bool) (int, error) {
	const soBindToIfindex = 62
	return syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, soBindToIfindex)
}
