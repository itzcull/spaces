package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

const snapshotPath = ".spaces/snapshot.json"

func pretty(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

func (o options) initialDeclaration(root string) ([]byte, error) {
	if o.configPath != "" {
		if len(o.templates) > 0 {
			return nil, fmt.Errorf("choose --config or --template")
		}
		info, e := o.Files.Lookup(o.configPath)
		if e != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected regular input: %s", o.configPath)
		}
		return o.Files.ReadFile(o.configPath)
	}
	if len(o.templates) > 0 {
		return pretty(map[string][]string{"templates": o.templates}), nil
	}
	layout := map[string]string{}
	if o.command == "adopt" {
		for _, key := range []string{"decisions", "meetings", "scratch", "repos", "spaces"} {
			for _, base := range []string{"", "knowledge", "context"} {
				path := filepath.Join(base, key)
				info, err := o.Files.Checked(root, path)
				if err != nil {
					return nil, err
				}
				if info == nil {
					continue
				}
				if !info.IsDir() || layout[key] != "" {
					return nil, fmt.Errorf("ambiguous %s: %s, %s; supply a reviewed --config", key, layout[key], path)
				}
				layout[key] = path
			}
		}
	}
	return pretty(map[string]any{"version": 1, "name": filepath.Base(root), "layout": layout}), nil
}

func (o options) adoptionLayout(data []byte, c *config) error {
	var input struct {
		Layout map[string]string `json:"layout"`
	}
	if err := json.Unmarshal(data, &input); err != nil {
		return err
	}
	for _, key := range sortedKeys(c.Layout) {
		origin := "default"
		if _, ok := input.Layout[key]; ok {
			origin = "inferred"
			if o.configPath != "" {
				origin = "configured"
			}
		}
		path := c.Layout[key]
		o.emit(map[string]string{"resource": key, "path": path, "origin": origin}, fmt.Sprintf("%s -> %s (%s)", key, path, origin))
	}
	return nil
}

func saveBaseline(files Files, root string, c *config) error {
	path := filepath.Join(root, snapshotPath)
	if err := files.EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	return files.CreateFile(path, pretty(c))
}

func baseline(files Files, root string) (*config, error) {
	info, err := files.Checked(root, snapshotPath)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, nil
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid snapshot")
	}
	data, err := files.ReadFile(filepath.Join(root, snapshotPath))
	if err != nil {
		return nil, err
	}
	m, err := resolveConfig(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", snapshotPath, err)
	}
	return m.Config, nil
}

type difference struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

func changesBetween(a, b *config) ([]difference, error) {
	var changes []difference
	keys := append(sortedKeys(a.Layout), sortedKeys(b.Layout)...)
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		from, to := a.Layout[k], b.Layout[k]
		if from == to {
			continue
		}
		kind := "relocate"
		if from == "" {
			kind = "add"
		} else if to == "" {
			kind = "unmanage"
		}
		changes = append(changes, difference{k, kind, from, to})
	}
	left, right := *a, *b
	left.Layout = nil
	right.Layout = nil
	var old, new map[string]json.RawMessage
	if err := json.Unmarshal(pretty(left), &old); err != nil {
		return nil, fmt.Errorf("decode previous configuration: %w", err)
	}
	if err := json.Unmarshal(pretty(right), &new); err != nil {
		return nil, fmt.Errorf("decode current configuration: %w", err)
	}
	for _, k := range []string{"name", "description", "conventions", "skills", "repos", "spaces"} {
		if string(old[k]) != string(new[k]) {
			changes = append(changes, difference{k, "update", string(old[k]), string(new[k])})
		}
	}
	return changes, nil
}

func (o options) compare(root string, c *config) (bool, error) {
	previous, err := baseline(o.Files, root)
	if err != nil {
		return false, err
	}
	if previous == nil {
		var keys []string
		switch o.command {
		case "sync", "check", "doctor", "plan", "migration plan":
			keys = []string{"meetings", "decisions", "spaces", "repos", "scratch"}
		case "decision create", "decision supersede":
			keys = []string{"decisions"}
		}
		for _, key := range keys {
			if c.Layout[key] == key {
				continue
			}
			info, err := o.Files.Checked(root, key)
			if err == nil && info == nil {
				continue
			}
			if err == nil && info.IsDir() {
				if entries, e := o.Files.ReadDir(filepath.Join(root, key)); e == nil && len(entries) == 0 {
					continue
				}
			}

			return false, fail(migrationHistory, "missing %s: existing %s may conflict with %s; restore or establish the reviewed baseline", snapshotPath, key, c.Layout[key])
		}
		if o.command == "config diff" {
			return false, fmt.Errorf("missing %s; restore it or establish a reviewed baseline", snapshotPath)
		}
		return false, nil
	}
	changes, err := changesBetween(previous, c)
	if err != nil {
		return false, err
	}
	moves, added, removed := false, false, false
	for _, change := range changes {
		added = added || change.Kind == "add"
		removed = removed || change.Kind == "unmanage"
		if change.Kind == "relocate" {
			moves = true
		} else if o.command != "config diff" {
			continue
		}
		if strings.HasPrefix(o.command, "decision ") {
			continue
		}
		o.emit(change, strings.Join([]string{change.Kind, change.Key, change.Before, "->", change.After}, " "))
	}
	if added && removed {
		moves = true
		if o.command == "config diff" || o.command == "plan" {
			o.emit(map[string]string{"kind": "ambiguous"}, "ambiguous identity change; review manually")
		}
	}
	return moves, nil
}
