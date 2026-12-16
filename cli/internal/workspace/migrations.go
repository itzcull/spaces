package workspace

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/itzcull/spaces/internal/resource"
)

func (Local) Walk(root string, visit fs.WalkDirFunc) error { return filepath.WalkDir(root, visit) }

func (l Local) Fingerprint(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Base(path), resource.Declaration) {
		return "", fmt.Errorf("refusing to move child space: %s", filepath.Dir(path))
	}
	if strings.EqualFold(filepath.Base(path), ".git") || strings.EqualFold(filepath.Base(path), ".spaces") || !utf8.ValidString(path) {
		return "", fmt.Errorf("refusing reserved or invalid path: %q", path)
	}
	if info.Mode().IsRegular() {
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, file)
		if err := errors.Join(err, file.Close()); err != nil {
			return "", err
		}
		return fmt.Sprintf("v2:file:%x", hash.Sum(nil)), nil
	}
	if !info.IsDir() {
		return "", fmt.Errorf("not a regular file or directory: %s", path)
	}
	if _, err := os.Lstat(filepath.Join(path, resource.Declaration)); !os.IsNotExist(err) {
		return "", fmt.Errorf("refusing to move child space: %s", path)
	}
	children, err := os.ReadDir(path)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(children))
	for _, child := range children {
		hash, err := l.Fingerprint(filepath.Join(path, child.Name()))
		if err != nil {
			return "", err
		}
		parts = append(parts, "["+resource.Quoted(child.Name())+", "+resource.Quoted(hash)+"]")
	}
	return "v2:directory:" + resource.Digest([]byte("["+strings.Join(parts, ", ")+"]")), nil
}

func (l Local) Move(root, from, to string) error {
	if _, err := Checked(root, from); err != nil {
		return err
	}
	if _, err := Checked(root, to); err != nil {
		return err
	}
	target := filepath.Join(root, to)
	if err := os.MkdirAll(filepath.Dir(target), os.ModePerm); err != nil {
		return err
	}
	if err := MoveExclusive(filepath.Join(root, from), target); err != nil {
		return fmt.Errorf("move %s to %s: %w", from, to, err)
	}
	return nil
}
