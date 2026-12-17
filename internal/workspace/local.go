package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Local struct{}

func (Local) SpacesHome() (string, error) {
	base, ok := os.LookupEnv("SPACES_HOME")
	if !ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "spaces")
	}
	if !filepath.IsAbs(base) {
		return "", errors.New("SPACES_HOME must be an absolute directory")
	}
	return base, nil
}

func (Local) Absolute(path string) (string, error) {
	// Cleaning before lookup can resolve link/.. to the wrong parent.
	if !filepath.IsAbs(path) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = cwd + "/" + path
	}
	return directoryPath(path), nil
}

func directoryPath(path string) string {
	for {
		path = strings.TrimRight(path, "/")
		if path == "" {
			return "/"
		}
		if !strings.HasSuffix(path, "/.") {
			return path
		}
		path = strings.TrimSuffix(path, "/.")
	}
}

func (Local) Stat(path string) (os.FileInfo, error)              { return os.Stat(path) }
func (Local) SameFile(a, b os.FileInfo) bool                     { return os.SameFile(a, b) }
func (Local) Lookup(path string) (os.FileInfo, error)            { return os.Lstat(path) }
func (Local) Checked(root, relative string) (os.FileInfo, error) { return Checked(root, relative) }
func (Local) ReadFile(path string) ([]byte, error)               { return os.ReadFile(path) }
func (Local) ReadDir(path string) ([]os.DirEntry, error)         { return os.ReadDir(path) }
func (Local) EnsureDir(path string) error                        { return os.MkdirAll(path, os.ModePerm) }
func (l Local) CreateRoot(root string) error {
	if err := l.EnsureDir(filepath.Dir(root)); err != nil {
		return err
	}
	return os.Mkdir(root, os.ModePerm)
}

// Init can create a root whose parent directories do not exist yet.
func (l Local) Canonical(path string) (string, error) {
	// Use the filesystem's spelling for both approval and journal keys.
	info, err := os.Lstat(path)
	if err == nil {
		resolved, err := physicalDirectory(path)
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", path, err)
		}
		if info.IsDir() {
			actual, err := os.Lstat(resolved)
			if err != nil || !os.SameFile(info, actual) {
				return "", fmt.Errorf("directory changed while resolving %s", path)
			}
		}
		return resolved, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	dir, name := filepath.Split(path)
	if name == ".." || name == "" {
		return "", fmt.Errorf("unresolved path: %s", path)
	}
	parent, err := l.Canonical(directoryPath(dir))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, name), nil
}

func (Local) CreateFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Close())
}

func (Local) Replace(path string, data []byte, mode os.FileMode) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".spaces-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
