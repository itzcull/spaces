package main

import (
	"golang.org/x/sys/unix"
	"time"
)

func checkoutBirth(root string) string {
	var stat unix.Statx_t
	if unix.Statx(unix.AT_FDCWD, root, unix.AT_SYMLINK_NOFOLLOW, unix.STATX_BTIME, &stat) != nil || stat.Mask&unix.STATX_BTIME == 0 {
		return ""
	}
	return time.Unix(stat.Btime.Sec, int64(stat.Btime.Nsec)).UTC().Format(time.RFC3339Nano)
}

func moveExclusive(from, to string) error {
	return unix.Renameat2(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_NOREPLACE)
}
