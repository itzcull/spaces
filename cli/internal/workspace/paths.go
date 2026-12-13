package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// A missing path is safe only if every existing ancestor belongs to this space.
func Checked(root, relative string) (os.FileInfo, error) {
	path := root
	parts := strings.Split(relative, "/")
	for i, part := range parts {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") || strings.EqualFold(part, "space.json") {
			return nil, fmt.Errorf("unsafe path: %s", relative)
		}
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing linked path: %s", path)
		}
		if info.IsDir() {
			if _, err := os.Lstat(filepath.Join(path, "space.json")); !os.IsNotExist(err) {
				return nil, fmt.Errorf("refusing child space: %s", path)
			}
			if _, err := os.Lstat(filepath.Join(path, ".git")); !os.IsNotExist(err) {
				return nil, fmt.Errorf("refusing child repository or inaccessible path: %s", path)
			}
		} else if i != len(parts)-1 {
			return nil, fmt.Errorf("expected a directory: %s", path)
		}
		if i == len(parts)-1 {
			return info, nil
		}
	}
	return nil, nil
}
