package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
)

const snapshotPath = ".spaces/snapshot.json"

func pretty(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}

func (o execution) initialDeclaration(root string) ([]byte, error) {
	if o.ConfigPath != "" {
		info, e := o.Files.Lookup(o.ConfigPath)
		if e != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("expected regular input: %s", o.ConfigPath)
		}
		return o.Files.ReadFile(o.ConfigPath)
	}
	return pretty(config{Version: 1, Name: filepath.Base(root), Root: "root", Types: map[string]*contentType{"root": {Kind: "folder", Accepts: []string{}}}}), nil
}

func saveBaseline(files ResourceStore, root string, c *config) error {
	path := filepath.Join(root, snapshotPath)
	if err := files.EnsureDir(filepath.Dir(path)); err != nil {
		return err
	}
	return files.CreateFile(path, pretty(c))
}

// Compare both declarations against the same folder instances. Never walk
// the old declaration: it could enter a folder the user now excludes.
func (m *manifest) includeInstances(instances []string) error {
	for _, path := range instances {
		if m.folders[path] != "" || m.Config.excluded(path) {
			continue
		}
		parent := m.folders[filepath.Dir(path)]
		key, _ := m.Config.classify(parent, filepath.Base(path), true)
		if key != "" {
			if err := m.includeFolder(path, key); err != nil {
				return err
			}
		}
	}
	return nil
}

func baseline(files ResourceReader, root string, instances []string) (*config, error) {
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
	m, err := Resolve(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", snapshotPath, err)
	}
	if err := m.includeInstances(instances); err != nil {
		return nil, err
	}
	return m.Config, nil
}

type Difference struct {
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

func changesBetween(a, b *config) ([]Difference, error) {
	var changes []Difference
	keys := append(sortedKeys(a.paths), sortedKeys(b.paths)...)
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		from, to := a.paths[k], b.paths[k]
		if from == to {
			continue
		}
		kind := "add"
		if to == "" {
			kind = "unmanage"
		}
		changes = append(changes, Difference{k, kind, from, to})
	}

	var old, new map[string]json.RawMessage
	if err := json.Unmarshal(pretty(a), &old); err != nil {
		return nil, fmt.Errorf("decode previous configuration: %w", err)
	}
	if err := json.Unmarshal(pretty(b), &new); err != nil {
		return nil, fmt.Errorf("decode current configuration: %w", err)
	}
	for _, k := range []string{"name", "description", "root", "metadata", "environment", "namingRules", "types", "exclude"} {
		if string(old[k]) != string(new[k]) {
			changes = append(changes, Difference{k, "update", string(old[k]), string(new[k])})
		}
	}
	return changes, nil
}

// A handwritten declaration may have no snapshot. Remember newly synced
// paths privately until a reviewed migration includes them in the snapshot.
func (s *state) baseline(files ResourceReader, root string, m manifest) (*config, error) {
	instances := sortedKeys(m.folders)
	c, err := baseline(files, root, instances)
	if err != nil || s.Synced == nil {
		return c, err
	}
	synced, err := Resolve(s.Synced)
	if err != nil {
		return nil, fail(MigrationHistory, "invalid sync baseline: %w", err)
	}
	if err := synced.includeInstances(instances); err != nil {
		return nil, err
	}
	if c == nil {
		return synced.Config, nil
	}
	// A reviewed migration replaces the old paths from the last sync.
	for _, moves := range m.Migrations {
		for _, step := range moves {
			for path := range synced.Config.paths {
				if containsPath(step.From, path) {
					delete(synced.Config.paths, path)
				}
			}
		}
	}
	for key, path := range synced.Config.paths {
		if _, ok := c.paths[key]; !ok {
			c.paths[key] = path
		}
	}
	return c, nil
}

func (o execution) compare(root string, m manifest, s *state) (bool, error) {
	previous, err := s.baseline(o.Files, root, m)
	if err != nil {
		return false, err
	}
	if previous == nil {
		if o.Command == "config diff" {
			return false, fmt.Errorf("missing %s; restore it or establish a reviewed baseline", snapshotPath)
		}
		return false, nil
	}
	changes, err := changesBetween(previous, m.Config)
	if err != nil {
		return false, err
	}
	added, removed := false, false
	for _, change := range changes {
		added = added || change.Kind == "add"
		removed = removed || change.Kind == "unmanage"
		if o.Command == "config diff" {
			o.emit(change)
		}
	}
	moves := added && removed
	if moves {
		if o.Command == "config diff" || o.Command == "plan" || o.Command == "check" || o.Command == "doctor" {
			o.emit(AmbiguousChange{})
		}
	}
	return moves, nil
}
