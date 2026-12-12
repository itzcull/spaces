package main

import (
	"golang.org/x/sys/unix"
	"time"
)

func checkoutBirth(root string) string {
	var stat unix.Stat_t
	if unix.Lstat(root, &stat) != nil {
		return ""
	}
	return time.Unix(stat.Btim.Sec, stat.Btim.Nsec).UTC().Format(time.RFC3339Nano)
}

func moveExclusive(from, to string) error {
	return unix.RenameatxNp(unix.AT_FDCWD, from, unix.AT_FDCWD, to, unix.RENAME_EXCL)
}
