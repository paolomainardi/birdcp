package bind

import (
	"errors"
	"net"
	"syscall"
)

func tie(fd int, i net.Interface, _ bool) error {
	err := syscall.BindToDevice(fd, i.Name)
	if errors.Is(err, syscall.EPERM) {
		return nil // before Linux 5.7 only root can, and the address still holds
	}
	return err
}
