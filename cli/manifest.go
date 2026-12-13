package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type registration struct {
	Declaration json.RawMessage `json:"declaration"`
	Root        string          `json:"root"`
	Home        string          `json:"home"`
	Manifest    *manifest       `json:"manifest"`
}

type manifest struct {
	Versions      []transition      `json:"-"`
	Fresh         bool              `json:"-"`
	PendingSkills []change          `json:"-"`
	Config        *config           `json:"-"`
	Source        string            `json:"-"`
	Directories   []string          `json:"directories"`
	Files         map[string]string `json:"files"`
	Migrations    [][]move          `json:"migrations"`
}

type move struct {
	Definition string `json:"definition,omitempty"`
	From       string `json:"from"`
	To         string `json:"to"`
}

// A registered root can be missing before the first sync.
func canonical(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if !os.IsNotExist(err) {
		return resolved, err
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return "", fmt.Errorf("unresolved path: %s", path)
	}
	parent, err := canonical(filepath.Dir(path))
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, filepath.Base(path)), nil
}

func resolveTarget(registry map[string]registration, target string) (string, registration, error) {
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
	path, err := filepath.Abs(target)
	if err != nil {
		return "", item, err
	}
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return "", item, err
	}
	if info != nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		return "", item, fmt.Errorf("expected a directory, not a link or file: %s", path)
	}
	root, err := canonical(path)
	if err != nil {
		return "", item, err
	}
	if !named {
		for _, entry := range registry {
			registered, err := canonical(entry.Root)
			other, statErr := os.Stat(entry.Root)
			if (err == nil && registered == root) || (info != nil && statErr == nil && os.SameFile(info, other)) {
				item = entry
				break
			}
		}
	}
	if item.Home != "" {
		home, err := canonical(item.Home)
		if err != nil {
			return "", item, err
		}
		rel, err := filepath.Rel(item.Home, item.Root)
		if err != nil || !filepath.IsLocal(rel) {
			return "", item, fmt.Errorf("invalid host path: %s", item.Root)
		}
		registered, err := canonical(item.Root)
		if err != nil || registered != filepath.Join(home, rel) {
			return "", item, fmt.Errorf("refusing linked host path: %s", item.Root)
		}
		root = registered
	}
	return root, item, nil
}

func loadManifest(root string, item registration, opt options) (manifest, error) {
	if len(item.Declaration) > 0 && string(item.Declaration) != "null" {
		if item.Manifest != nil {
			return manifest{}, errors.New("multiple host declarations")
		}
		m, err := opt.Templates.Resolve(item.Declaration)
		if err != nil {
			return m, fmt.Errorf("host declaration: %w", err)
		}
		item.Manifest = &m
	}
	local := filepath.Join(root, "space.json")
	explicit := opt.configPath != "" && opt.command != "init" && opt.command != "adopt"
	if explicit {
		if _, err := os.Lstat(opt.configPath); err != nil {
			return manifest{}, err
		}
		if filepath.Base(opt.configPath) != "space.json" {
			if _, e := os.Lstat(local); !os.IsNotExist(e) {
				return manifest{}, fmt.Errorf("both external and checkout declare this space")
			}
		}
		local = opt.configPath
	}
	info, err := os.Lstat(local)
	if err != nil && (explicit || !os.IsNotExist(err)) {
		return manifest{}, err
	}
	if info != nil && !info.Mode().IsRegular() {
		return manifest{}, fmt.Errorf("expected a regular file: %s", local)
	}
	if opt.command == "init" || opt.command == "adopt" {
		if item.Manifest != nil {
			return manifest{}, errors.New("space already declared by host")
		}
		if info != nil {
			return manifest{}, fmt.Errorf("declaration already exists: %s", local)
		}
		if opt.command == "adopt" {
			if _, err := os.Stat(root); err != nil {
				return manifest{}, fmt.Errorf("adopt requires an existing directory: %w", err)
			}
		}
		data, err := opt.initialDeclaration(root)
		if err != nil {
			return manifest{}, err
		}
		m, err := opt.Templates.Resolve(data)
		if err != nil {
			if opt.configPath == "" && len(opt.templates) == 0 && !namePattern.MatchString(filepath.Base(root)) {
				return m, fmt.Errorf("%w; try spaces %s %q --config INPUT", err, opt.command, root)
			}
			return m, err
		}
		if m.Config != nil {
			if err := m.Config.validateSources(root, opt.Service); err != nil {
				return m, err
			}
		}
		if err := opt.protectChildren(root, m); err != nil {
			return m, err
		}
		if opt.command == "init" {
			if err = os.MkdirAll(filepath.Dir(root), os.ModePerm); err != nil {
				return m, err
			}
			if err = os.Mkdir(root, os.ModePerm); err != nil {
				return m, err
			}
		}
		m.Source = local
		if m.Config != nil {
			if info, err := checked(root, snapshotPath); err != nil || info != nil {
				return m, fmt.Errorf("unsafe or existing %s", snapshotPath)
			}
		}
		if opt.command == "adopt" {
			if m.Config != nil {
				for _, dir := range m.Directories {
					info, err := checked(root, dir)
					if err != nil || info != nil && !info.IsDir() {
						return m, &pathConflict{dir}
					}
				}
				if _, err := (node{Path: root}).children(m.Config); err != nil {
					return m, err
				}
				if err := opt.adoptionLayout(data, m.Config); err != nil {
					return m, err
				}
			}
			if opt.dryRun {
				change{status: "create", path: "space.json"}.report(root, m, opt)
				if m.Config != nil {
					change{status: "create", path: snapshotPath}.report(root, m, opt)
				}
				return m, nil
			}
		}
		if err = createFile(local, append(bytes.TrimSpace(data), '\n')); err != nil {
			return m, err
		}
		change{status: "created", path: "space.json"}.report(root, m, opt)
		if m.Config != nil {
			if err := saveBaseline(root, m.Config); err != nil {
				return m, err
			}
			change{status: "created", path: snapshotPath}.report(root, m, opt)
		}
		return m, nil
	}
	if item.Manifest != nil {
		if info != nil {
			return manifest{}, errors.New("both host and checkout declare this space")
		}
		m := *item.Manifest
		if err = m.validate(); err != nil {
			return m, err
		}
		if opt.command == "sync" {
			if err := opt.protectChildren(root, m); err != nil {
				return m, err
			}
			if m.Config != nil {
				if err := m.Config.validateSources(root, opt.Service); err != nil {
					return m, err
				}
			}
			return m, os.MkdirAll(root, os.ModePerm)
		}
		return m, nil
	}
	if info == nil {
		return manifest{}, fmt.Errorf("no declaration at %s; use init or adopt", local)
	}
	data, err := os.ReadFile(local)
	if err != nil {
		return manifest{}, err
	}
	m, err := opt.Templates.Resolve(data)
	m.Source = local
	if err != nil {
		return m, fmt.Errorf("%s: %w", local, err)
	}
	return m, nil
}
