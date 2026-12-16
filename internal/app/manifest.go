package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/itzcull/spaces/internal/resource"
)

type registration struct {
	Declaration json.RawMessage `json:"declaration"`
	Root        string          `json:"root"`
	Home        string          `json:"home"`
}

func (r registration) hostDefined() bool {
	return len(r.Declaration) > 0 && string(r.Declaration) != "null"
}

type manifest struct {
	Versions    []transition
	Fresh       bool
	Config      *config
	Source      string
	Directories []string
	folders     map[string]string
	files       map[string]string
	findings    []FileFinding
	Migrations  [][]move
}

type move struct {
	Definition string `json:"definition,omitempty"`
	From       string `json:"from"`
	To         string `json:"to"`
}

func (opt Service) resolveTarget(registry map[string]registration, target string) (string, registration, error) {
	var item registration
	var named bool
	if !filepath.IsAbs(target) {
		item, named = registry[target]
	}
	if named {
		target = item.Root
	}
	if target == "" {
		return "", item, errors.New("empty space root")
	}
	path, err := opt.Locations.Absolute(target)
	if err != nil {
		return "", item, err
	}
	info, err := opt.Files.Lookup(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", item, err
	}
	if info != nil && (info.Mode()&fs.ModeSymlink != 0 || !info.IsDir()) {
		return "", item, fmt.Errorf("expected a directory, not a link or file: %s", path)
	}
	root, err := opt.Locations.Canonical(path)
	if err != nil {
		return "", item, err
	}
	if !named {
		for _, entry := range registry {
			registered, err := opt.Locations.Canonical(entry.Root)
			other, statErr := opt.Locations.Stat(entry.Root)
			if (err == nil && registered == root) || (info != nil && statErr == nil && opt.Locations.SameFile(info, other)) {
				item = entry
				break
			}
		}
	}
	if item.Home != "" {
		home, err := opt.Locations.Canonical(item.Home)
		if err != nil {
			return "", item, err
		}
		rel, err := filepath.Rel(item.Home, item.Root)
		if err != nil || !filepath.IsLocal(rel) {
			return "", item, fmt.Errorf("invalid host path: %s", item.Root)
		}
		registered, err := opt.Locations.Canonical(item.Root)
		if err != nil || registered != filepath.Join(home, rel) {
			return "", item, fmt.Errorf("refusing linked host path: %s", item.Root)
		}
		root = registered
	}
	return root, item, nil
}

func loadManifest(root string, item registration, opt execution) (manifest, error) {
	local := filepath.Join(root, resource.Declaration)
	info, err := opt.Files.Lookup(local)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return manifest{}, err
	}
	if item.hostDefined() {
		if opt.Command == "init" || opt.Command == "adopt" {
			return manifest{}, errors.New("space already declared by host")
		}
		if info != nil || opt.ConfigPath != "" {
			return manifest{}, errors.New("both host and checkout declare this space")
		}
		m, err := Resolve(item.Declaration)
		if err != nil {
			return m, fmt.Errorf("host declaration: %w", err)
		}
		if opt.Command == "sync" {
			if err := opt.protectChildren(root, m); err != nil {
				return m, err
			}
			return m, opt.Files.EnsureDir(root)
		}
		return m, nil
	}
	if opt.Command == "init" || opt.Command == "adopt" {
		if info != nil {
			return manifest{}, fmt.Errorf("declaration already exists: %s", local)
		}
		return opt.createDeclaration(root, local)
	}
	if info == nil {
		return manifest{}, fmt.Errorf("no declaration at %s; use init or adopt", local)
	}
	if !info.Mode().IsRegular() {
		return manifest{}, fmt.Errorf("expected a regular file: %s", local)
	}
	data, err := opt.Files.ReadFile(local)
	if err != nil {
		return manifest{}, err
	}
	m, err := Resolve(data)
	m.Source = local
	if err != nil {
		return m, fmt.Errorf("%s: %w", local, err)
	}
	return m, nil
}

func (opt execution) createDeclaration(root, local string) (manifest, error) {
	data, err := opt.initialDeclaration(root)
	if err != nil {
		return manifest{}, err
	}
	m, err := Resolve(data)
	if err != nil {
		if opt.ConfigPath == "" && !namePattern.MatchString(filepath.Base(root)) {
			return m, fmt.Errorf("%w; try spaces %s %q --config INPUT", err, opt.Command, root)
		}
		return m, err
	}
	if err := opt.protectChildren(root, m); err != nil {
		return m, err
	}
	m.Source = local
	if opt.Command == "init" {
		if err := opt.Files.CreateRoot(root); err != nil {
			return m, err
		}
	} else {
		if _, err := opt.Locations.Stat(root); err != nil {
			return m, fmt.Errorf("adopt requires an existing directory: %w", err)
		}
		for _, dir := range m.Directories {
			info, err := m.checkedFolder(opt.Files, root, dir)
			if err != nil || info != nil && !info.IsDir() {
				return m, &PathConflict{dir}
			}
		}
		for _, path := range m.Directories {
			opt.emit(Adoption{m.folders[path], path, "configured"})
		}
	}
	if info, err := opt.Files.Checked(root, snapshotPath); err != nil || info != nil {
		return m, fmt.Errorf("unsafe or existing %s", snapshotPath)
	}
	if opt.DryRun {
		opt.emit(ResourceFinding{Path: resource.Declaration, Status: "create"})
		opt.emit(ResourceFinding{Path: snapshotPath, Status: "create"})
		return m, nil
	}
	if err := opt.Files.CreateFile(local, append(bytes.TrimSpace(data), '\n')); err != nil {
		return m, err
	}
	opt.created(resource.Declaration)
	if err := saveBaseline(opt.Files, root, m.Config); err != nil {
		return m, err
	}
	opt.created(snapshotPath)
	return m, nil
}
