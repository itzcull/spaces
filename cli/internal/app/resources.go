package app

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// An unmanaged folder must be a directory, but its own spaces.json is private.
func (m manifest) checkedFolder(files Files, root, path string) (fs.FileInfo, error) {
	if m.Config.Types[m.folders[path]].managed() {
		return files.Checked(root, path)
	}
	if parent := filepath.Dir(path); parent != "." {
		if _, err := files.Checked(root, parent); err != nil {
			return nil, err
		}
	}
	info, err := files.Lookup(filepath.Join(root, path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err == nil && info.Mode()&fs.ModeSymlink != 0 {
		return nil, &PathConflict{path}
	}
	return info, err
}

func (m manifest) inspectTree(files Files, root string) []ResourceFinding {
	var changes []ResourceFinding
	for _, path := range m.Directories {
		info, err := m.checkedFolder(files, root, path)
		if err != nil || info != nil && !info.IsDir() {
			changes = append(changes, ResourceFinding{Path: path, Status: "conflict"})
		} else if info == nil {
			changes = append(changes, ResourceFinding{Path: path, Status: "missing"})
		}
	}
	return changes
}

func (o execution) created(path string) {
	o.out.Changed = true
	o.emit(ResourceFinding{Path: path, Status: "created"})
}

func (o execution) synchronize(root string, m manifest, changes []ResourceFinding) error {
	for _, change := range changes {
		info, err := m.checkedFolder(o.Files, root, change.Path)
		if err != nil {
			return err
		}
		if info != nil {
			if !info.IsDir() {
				return &PathConflict{change.Path}
			}
			continue
		}
		if err := o.Files.EnsureDir(filepath.Join(root, change.Path)); err != nil {
			return err
		}
		o.created(change.Path)
	}
	return nil
}
