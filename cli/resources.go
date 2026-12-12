package main

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rogpeppe/go-internal/diff"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

func pathKey(relative string) string {
	return norm.NFD.String(cases.Fold().String(relative))
}

func (m manifest) validate() error {
	paths := map[string]bool{}
	for _, path := range append(slices.Sorted(maps.Keys(m.Files)), m.Directories...) {
		key := pathKey(path)
		if !safePath(path) {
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

// A missing path is safe only if every existing ancestor belongs to this space.
func checked(root, relative string) (os.FileInfo, error) {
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

type change struct {
	status, path string
	current      []byte
}

func inspectTree(root string, m manifest, s *state) ([]change, error) {
	var changes []change
	for _, path := range m.Directories {
		info, err := checked(root, path)
		if err != nil || (info != nil && !info.IsDir()) {
			changes = append(changes, change{"conflict", path, nil})
		} else if info == nil {
			changes = append(changes, change{"missing", path, nil})
		}
	}
	for _, path := range slices.Sorted(maps.Keys(m.Files)) {
		info, err := checked(root, path)
		switch {
		case err != nil || (info != nil && !info.Mode().IsRegular()):
			changes = append(changes, change{"conflict", path, nil})
		case info == nil:
			changes = append(changes, change{"create", path, nil})
		default:
			data, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				return nil, err
			}
			if string(data) == m.Files[path] {
				continue
			}
			if s.Files[path] == digest(data) {
				changes = append(changes, change{"update", path, data})
			} else {
				changes = append(changes, change{"conflict", path, nil})
			}
		}
	}
	return changes, nil
}

func (c change) report(root string, m manifest, opt options) {
	file := c.status == "create" || c.status == "update"
	if opt.directoriesOnly && c.status != "missing" {
		if opt.json {
			opt.emit(map[string]string{"status": "deferred", "path": c.path, "action": c.status}, "")
		} else {
			fmt.Fprintf(os.Stderr, "Deferred %s %s; review with spaces plan at %s\n", c.status, c.path, root)
		}
		return
	}
	switch opt.command {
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
		opt.out.changed = true
	}
	item := map[string]string{"status": c.status, "path": c.path}
	line := c.status + " " + c.path
	if c.status == "conflict" {
		item["reason"] = "unsafe path, unmanaged content or local edits"
	}
	if opt.diff && file {
		item["diff"] = string(diff.Diff("current/"+c.path, c.current, "proposed/"+c.path, []byte(m.Files[c.path])))
		line += "\n" + strings.TrimSuffix(item["diff"], "\n")
	}
	opt.emit(item, line)
}

func synchronize(root string, m manifest, s *state, changes []change, directoriesOnly bool) ([]change, error) {
	for i, c := range changes {
		if directoriesOnly && c.status != "missing" {
			continue
		}
		info, err := checked(root, c.path)
		if err != nil {
			return changes[:i], err
		}
		path := filepath.Join(root, c.path)
		switch c.status {
		case "missing":
			err = os.MkdirAll(path, os.ModePerm)
		case "create":
			if err = os.MkdirAll(filepath.Dir(path), os.ModePerm); err == nil {
				err = createFile(path, []byte(m.Files[c.path]))
			}
		case "update":
			if info == nil || !info.Mode().IsRegular() {
				return changes[:i], fmt.Errorf("file changed during synchronization: %s", path)
			}
			var data []byte
			data, err = os.ReadFile(path)
			if err != nil {
				return changes[:i], err
			}
			if s.Files[c.path] != digest(data) {
				return changes[:i], fmt.Errorf("file changed during synchronization: %s", path)
			}
			err = replace(path, []byte(m.Files[c.path]), info.Mode().Perm())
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
			s.Files[path] = digest([]byte(text))
		}
	}
	return changes, s.save()
}
