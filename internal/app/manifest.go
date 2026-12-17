package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/itzcull/spaces/internal/resource"
)

type manifest struct {
	Versions        []transition
	Fresh           bool
	Config          *config
	Source          string
	declaration     []byte
	Directories     []string
	observedFolders []string
	folders         map[string]string
	files           map[string]string
	findings        []FileFinding
	permissions     []PermissionFinding
	Migrations      [][]move
}

type move struct {
	Definition string `json:"definition,omitempty"`
	From       string `json:"from"`
	To         string `json:"to"`
}

func (opt Service) resolveTarget(target string) (string, error) {
	path, err := opt.Locations.Absolute(target)
	if err != nil {
		return "", err
	}
	info, err := opt.Files.Lookup(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if info != nil && (info.Mode()&fs.ModeSymlink != 0 || !info.IsDir()) {
		return "", fmt.Errorf("expected a directory, not a link or file: %s", path)
	}
	return opt.Locations.Canonical(path)
}

func (svc Service) enclosingRoot(start string) (string, error) {
	if _, err := svc.Locations.Stat(start); err != nil {
		return "", err
	}
	for dir := start; ; dir = filepath.Dir(dir) {
		_, err := svc.Files.Lookup(filepath.Join(dir, resource.Declaration))
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if filepath.Dir(dir) == dir {
			return "", fmt.Errorf("no %s in %s or its parents", resource.Declaration, start)
		}
	}
}

func loadManifest(root string, opt execution) (manifest, error) {
	local := filepath.Join(root, resource.Declaration)
	info, err := opt.Files.Lookup(local)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return manifest{}, err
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
	m, err := resolve(data, root, opt.Files)
	m.Source = local
	m.declaration = data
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
