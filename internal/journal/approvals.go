package journal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/itzcull/spaces/internal/resource"
	"github.com/itzcull/spaces/internal/workspace"
)

func approvalPath(root string) (string, error) {
	base, err := stateHome()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("activation requires an absolute state directory")
	}
	local := workspace.Local{}
	base, err = local.Absolute(base)
	if err != nil {
		return "", err
	}
	base, err = local.Canonical(base)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "spaces", "approvals")
	for p := dir; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(filepath.Join(p, resource.Declaration)); err == nil {
			return "", errors.New("approval store must be outside all spaces")
		} else if !os.IsNotExist(err) {
			return "", err
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	path := filepath.Join(dir, resource.Digest([]byte(root)))
	for _, p := range []string{filepath.Dir(dir), dir, path} {
		info, err := os.Lstat(p)
		if os.IsNotExist(err) {
			break
		}
		if err != nil {
			return "", err
		}
		valid := info.IsDir()
		if p == path {
			valid = info.Mode().IsRegular()
		}
		if !valid || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
			return "", fmt.Errorf("expected private, user-owned approval storage: %s", p)
		}
	}
	return path, nil
}

func approvalDigest(root, digest string) (string, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	born := checkoutBirth(root)
	if !info.IsDir() || born == "" {
		return "", fmt.Errorf("cannot verify checkout identity: %s", root)
	}
	stat := info.Sys().(*syscall.Stat_t)
	identity := fmt.Sprintf("%q %d %d %s %s", root, stat.Dev, stat.Ino, born, digest)
	return resource.Digest([]byte(identity)), nil
}

func (Store) Approve(root, digest string) error {
	path, err := approvalPath(root)
	if err != nil {
		return err
	}
	value, err := approvalDigest(root, digest)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return workspace.Local{}.Replace(path, []byte(value), 0600)
}

func (Store) Approved(root, digest string) (bool, error) {
	path, err := approvalPath(root)
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	value, err := approvalDigest(root, digest)
	return err == nil && string(data) == value, err
}

func (Store) Revoke(root string) error {
	path, err := approvalPath(root)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
