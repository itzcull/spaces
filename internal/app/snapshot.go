package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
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

func (o execution) initialDeclaration(root string) ([]byte, error) {
	if o.From != "" {
		item, err := o.registryItem(o.From, "space")
		return item.data, err
	}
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

// Compare the public JSON fields, not derived folder paths and compiled rules.
func (c *config) settings() (map[string]any, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var values map[string]any
	err = json.Unmarshal(data, &values)
	return values, err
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

	old, err := a.settings()
	if err != nil {
		return nil, fmt.Errorf("read previous configuration: %w", err)
	}
	new, err := b.settings()
	if err != nil {
		return nil, fmt.Errorf("read current configuration: %w", err)
	}
	for _, k := range []string{"name", "description", "root", "metadata", "environment", "namingRules", "types", "exclude"} {
		if !reflect.DeepEqual(old[k], new[k]) {
			changes = append(changes, Difference{k, "update", settingText(old[k]), settingText(new[k])})
		}
	}
	return changes, nil
}

func settingText(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSuffix(string(pretty(value)), "\n")
}

// A handwritten declaration may have no snapshot. Remember newly synced
// paths privately until a reviewed migration includes them in the snapshot.
func (s *state) baseline(files ResourceReader, root string, m manifest) (*config, error) {
	if s.Synced == nil {
		return baseline(files, root, m.observedFolders)
	}
	synced, err := Resolve(s.Synced)
	if err != nil {
		return nil, fail(MigrationHistory, "invalid sync baseline: %w", err)
	}
	if err := synced.includeInstances(m.observedFolders); err != nil {
		return nil, err
	}
	// A later sync may have created required folders. Do not reinterpret
	// them as optional instances of an older snapshot.
	var instances []string
	for _, path := range m.observedFolders {
		if synced.Config.paths[path] == "" {
			instances = append(instances, path)
		}
	}
	c, err := baseline(files, root, instances)
	if err != nil {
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
