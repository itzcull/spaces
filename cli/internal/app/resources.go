package app

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/itzcull/spaces/internal/resource"
)

func (m manifest) validate() error {
	paths := map[string]bool{}
	for _, path := range append(slices.Sorted(maps.Keys(m.Files)), m.Directories...) {
		key := resource.PathKey(path)
		if !resource.SafePath(path) {
			return fmt.Errorf("unsafe resource: %s", path)
		}
		if _, ok := paths[key]; ok {
			return fmt.Errorf("conflicting resource paths: %s", path)
		}
		_, file := m.Files[path]
		paths[key] = file
	}
	for path := range paths {
		for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
			if paths[parent] {
				return fmt.Errorf("file blocks resource: %s", parent)
			}
		}
	}
	if len(m.Versions) > 0 {
		return nil
	}
	return m.validateMoves(paths)
}

type change struct {
	status, path string
	current      []byte
}

func inspectTree(files ResourceReader, root string, m manifest, s *state) ([]change, error) {
	var changes []change
	for _, path := range m.Directories {
		info, err := files.Checked(root, path)
		if err != nil || (info != nil && !info.IsDir()) {
			changes = append(changes, change{"conflict", path, nil})
		} else if info == nil {
			changes = append(changes, change{"missing", path, nil})
		}
	}
	for _, path := range slices.Sorted(maps.Keys(m.Files)) {
		info, err := files.Checked(root, path)
		switch {
		case err != nil || (info != nil && !info.Mode().IsRegular()):
			changes = append(changes, change{"conflict", path, nil})
		case info == nil:
			changes = append(changes, change{"create", path, nil})
		default:
			data, err := files.ReadFile(filepath.Join(root, path))
			if err != nil {
				return nil, err
			}
			if action := resource.FileAction(m.Files[path], data, s.Files[path]); action != "" {
				changes = append(changes, change{action, path, data})
			}
		}
	}
	return changes, nil
}

func (c change) report(m manifest, opt execution) {
	if opt.DirectoriesOnly && c.status != "missing" {
		opt.emit(ResourceFinding{Path: c.path, Status: "deferred", Action: c.status})
		return
	}
	switch opt.Command {
	case "plan":
		if c.status == "missing" {
			c.status = "mkdir"
		}
	case "sync", "init":
		switch c.status {
		case "missing", "create":
			c.status = "created"
		case "update":
			c.status = "updated"
		}
	}
	if c.status == "created" || c.status == "updated" {
		opt.out.Changed = true
	}
	opt.emit(ResourceFinding{Path: c.path, Status: c.status, Current: c.current, Proposed: m.Files[c.path]})
}

func synchronize(files ResourceStore, root string, m manifest, s *state, changes []change, directoriesOnly bool) ([]change, error) {
	for i, c := range changes {
		if directoriesOnly && c.status != "missing" {
			continue
		}
		info, err := files.Checked(root, c.path)
		if err != nil {
			return changes[:i], err
		}
		path := filepath.Join(root, c.path)
		switch c.status {
		case "missing":
			err = files.EnsureDir(path)
		case "create":
			if err = files.EnsureDir(filepath.Dir(path)); err == nil {
				err = files.CreateFile(path, []byte(m.Files[c.path]))
			}
		case "update":
			if info == nil || !info.Mode().IsRegular() {
				return changes[:i], fmt.Errorf("file changed during synchronization: %s", path)
			}
			var data []byte
			data, err = files.ReadFile(path)
			if err != nil {
				return changes[:i], err
			}
			if s.Files[c.path] != resource.Digest(data) {
				return changes[:i], fmt.Errorf("file changed during synchronization: %s", path)
			}
			err = files.Replace(path, []byte(m.Files[c.path]), info.Mode().Perm())
		}
		if err != nil {
			return changes[:i], err
		}
	}
	if directoriesOnly {
		return changes, nil
	}
	if len(m.Files) > 0 || s.Files != nil {
		s.Files = map[string]string{}
		for path, text := range m.Files {
			s.Files[path] = resource.Digest([]byte(text))
		}
	}
	return changes, s.save()
}
