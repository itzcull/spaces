package workspace

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func physicalDirectory(path string) (string, error) {
	fd, err := unix.Open(path, unix.O_DIRECTORY|unix.O_EVTONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", err
	}

	var buf [unix.PathMax]byte
	_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), unix.F_GETPATH, uintptr(unsafe.Pointer(&buf[0])))
	err = unix.Close(fd)
	if errno != 0 {
		return "", errno
	}
	return unix.ByteSliceToString(buf[:]), err
}
