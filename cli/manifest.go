package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type registration struct {
	Root     string    `json:"root"`
	Home     string    `json:"home"`
	Manifest *manifest `json:"manifest"`
}

type manifest struct {
	Directories []string          `json:"directories"`
	Files       map[string]string `json:"files"`
	Migrations  [][]move          `json:"migrations"`
}

type move struct {
	From string `json:"from"`
	To   string `json:"to"`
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
	item, named := registry[target]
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

func resolve(argument, value string) (manifest, error) {
	args := []string{"--eval", "--strict", "--json", "--argstr", argument, value}
	if lib := os.Getenv("SPACES_LIB"); lib != "" {
		args = append(args, "--argstr", "libPath", lib)
	}
	resolver := os.Getenv("SPACES_RESOLVER")
	if resolver == "" {
		return manifest{}, errors.New("SPACES_RESOLVER is not set; use the packaged CLI")
	}
	cmd := exec.Command("nix-instantiate", append(args, resolver)...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return manifest{}, fmt.Errorf("invalid declaration %s: %w", value, err)
	}
	var m manifest
	if err = json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("invalid Nix manifest: %w", err)
	}
	return m, m.validate()
}

func loadManifest(root string, item registration, opt options) (manifest, error) {
	local := filepath.Join(root, "space.json")
	info, err := os.Lstat(local)
	if err != nil && !os.IsNotExist(err) {
		return manifest{}, err
	}
	if info != nil && !info.Mode().IsRegular() {
		return manifest{}, fmt.Errorf("expected a regular file: %s", local)
	}
	if opt.command == "init" || opt.command == "adopt" {
		if item.Manifest != nil {
			return manifest{}, errors.New("space already declared by host")
		}
		if len(opt.templates) == 0 {
			opt.templates = []string{"base"}
		}
		data, err := json.MarshalIndent(map[string][]string{"templates": opt.templates}, "", "  ")
		if err != nil {
			return manifest{}, err
		}
		m, err := resolve("input", string(data))
		if err != nil {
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
		return m, createFile(local, append(data, '\n'))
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
			return m, os.MkdirAll(root, os.ModePerm)
		}
		return m, nil
	}
	if info == nil {
		return manifest{}, fmt.Errorf("no declaration at %s; use init or adopt", local)
	}
	return resolve("inputFile", local)
}
