package workspace

import (
	"errors"
	"fmt"

	"github.com/itzcull/spaces/internal/app"
	"golang.org/x/sys/unix"
)

func (Local) Lock(root string) (func() error, error) {
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	unlock := func() error { return unix.Close(fd) }
	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		if errors.Is(err, unix.EWOULDBLOCK) {
			return unlock, app.ErrBusy
		}
		return unlock, fmt.Errorf("lock %s: %w", root, err)
	}
	return unlock, nil
}
