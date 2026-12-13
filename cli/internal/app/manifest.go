package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
	explicit := opt.ConfigPath != "" && opt.Command != "init" && opt.Command != "adopt"
	if explicit {
		if _, err := opt.Files.Lookup(opt.ConfigPath); err != nil {
			return manifest{}, err
		}
		if filepath.Base(opt.ConfigPath) != "space.json" {
			if _, e := opt.Files.Lookup(local); !errors.Is(e, fs.ErrNotExist) {
				return manifest{}, fmt.Errorf("both external and checkout declare this space")
			}
		}
		local = opt.ConfigPath
	}
	info, err := opt.Files.Lookup(local)
	if err != nil && (explicit || !errors.Is(err, fs.ErrNotExist)) {
		return manifest{}, err
	}
	if info != nil && !info.Mode().IsRegular() {
		return manifest{}, fmt.Errorf("expected a regular file: %s", local)
	}
	if opt.Command == "init" || opt.Command == "adopt" {
		if item.Manifest != nil {
			return manifest{}, errors.New("space already declared by host")
		}
		if info != nil {
			return manifest{}, fmt.Errorf("declaration already exists: %s", local)
		}
		if opt.Command == "adopt" {
			if _, err := opt.Locations.Stat(root); err != nil {
				return manifest{}, fmt.Errorf("adopt requires an existing directory: %w", err)
			}
		}
		data, err := opt.initialDeclaration(root)
		if err != nil {
			return manifest{}, err
		}
		m, err := opt.Templates.Resolve(data)
		if err != nil {
			if opt.ConfigPath == "" && len(opt.TemplateNames) == 0 && !namePattern.MatchString(filepath.Base(root)) {
				return m, fmt.Errorf("%w; try spaces %s %q --config INPUT", err, opt.Command, root)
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
		if opt.Command == "init" {
			if err = opt.Files.CreateRoot(root); err != nil {
				return m, err
			}
		}
		m.Source = local
		if m.Config != nil {
			if info, err := opt.Files.Checked(root, snapshotPath); err != nil || info != nil {
				return m, fmt.Errorf("unsafe or existing %s", snapshotPath)
			}
		}
		if opt.Command == "adopt" {
			if m.Config != nil {
				for _, dir := range m.Directories {
					info, err := opt.Files.Checked(root, dir)
					if err != nil || info != nil && !info.IsDir() {
						return m, &PathConflict{dir}
					}
				}
				if _, err := (SpaceNode{Path: root}).children(opt.Files, m.Config); err != nil {
					return m, err
				}
				if err := opt.adoptionLayout(data, m.Config); err != nil {
					return m, err
				}
			}
			if opt.DryRun {
				change{status: "create", path: "space.json"}.report(root, m, opt)
				if m.Config != nil {
					change{status: "create", path: snapshotPath}.report(root, m, opt)
				}
				return m, nil
			}
		}
		if err = opt.Files.CreateFile(local, append(bytes.TrimSpace(data), '\n')); err != nil {
			return m, err
		}
		change{status: "created", path: "space.json"}.report(root, m, opt)
		if m.Config != nil {
			if err := saveBaseline(opt.Files, root, m.Config); err != nil {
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
		if opt.Command == "sync" {
			if err := opt.protectChildren(root, m); err != nil {
				return m, err
			}
			if m.Config != nil {
				if err := m.Config.validateSources(root, opt.Service); err != nil {
					return m, err
				}
			}
			return m, opt.Files.EnsureDir(root)
		}
		return m, nil
	}
	if info == nil {
		return manifest{}, fmt.Errorf("no declaration at %s; use init or adopt", local)
	}
	data, err := opt.Files.ReadFile(local)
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
