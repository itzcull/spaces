package app

import "path/filepath"

func inspectTree(files ResourceReader, root string, dirs []string) []ResourceFinding {
	var changes []ResourceFinding
	for _, path := range dirs {
		info, err := files.Checked(root, path)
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

func (o execution) synchronize(root string, changes []ResourceFinding) error {
	for _, change := range changes {
		info, err := o.Files.Checked(root, change.Path)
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
