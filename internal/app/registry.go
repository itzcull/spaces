package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

type catalogue struct {
	RequiredFiles map[string]map[string]string `json:"requiredFiles,omitempty"`
	Version       int                          `json:"version"`
	Spaces        []string                     `json:"spaces"`
	Types         map[string]string            `json:"types"`
}

func catalogueItem(read func(string) ([]byte, error), name, kind string) (json.RawMessage, error) {
	var c catalogue
	return c.item(read, name, kind)
}

func (c *catalogue) item(read func(string) ([]byte, error), name, kind string) (json.RawMessage, error) {
	if read == nil {
		return nil, fmt.Errorf("no registry configured")
	}
	index, err := read("registry/registry.json")
	if err != nil {
		return nil, err
	}
	if err := decode(index, c); err != nil {
		return nil, err
	}
	if c.Version != 1 || c.Spaces == nil || c.Types == nil {
		return nil, fmt.Errorf("invalid registry catalogue")
	}
	if err := uniqueValues("spaces", c.Spaces); err != nil {
		return nil, err
	}
	for _, key := range c.Spaces {
		if !namePattern.MatchString(key) || c.Types[key] != "" {
			return nil, fmt.Errorf("invalid or ambiguous space %q", key)
		}
	}
	for key, release := range c.Types {
		if !namePattern.MatchString(key) || !releasePattern.MatchString(release) {
			return nil, fmt.Errorf("invalid type release for %q", key)
		}
	}
	if name == "" {
		return index, nil
	}
	if kind != "type" && slices.Contains(c.Spaces, name) {
		return read("registry/spaces/" + name + "/spaces.json")
	}
	if release, ok := c.Types[name]; kind != "space" && ok {
		return read("registry/types/" + name + "/" + release + ".json")
	}
	return nil, fmt.Errorf("unknown registry item %q for this command", name)
}

// A pinned check uses neither the target's declaration nor its migration history.
func (o execution) checkDefinition(root string) (bool, error) {
	var c catalogue
	data, err := c.item(o.Registry, o.Definition, "space")
	if err != nil {
		return false, err
	}
	o.out.Root = root
	o.out.Source = "registry/spaces/" + o.Definition + "/spaces.json"
	m, err := Resolve(data)
	if err != nil {
		return false, err
	}
	if err := o.inspectContents(root, &m); err != nil {
		return false, err
	}
	files := c.RequiredFiles[o.Definition]
	for key, name := range files {
		if t := m.Config.Types[key]; t == nil || t.Kind != "folder" || !resource.SafePath(name) || strings.Contains(name, "/") {
			return false, fmt.Errorf("invalid required file for %s", key)
		}
	}
	for _, dir := range append([]string{"."}, m.observedFolders...) {
		name := files[m.folders[dir]]
		if name == "" {
			continue
		}
		entries, err := o.Files.ReadDir(filepath.Join(root, dir))
		if err != nil {
			return false, err
		}
		found := false
		for _, entry := range entries {
			if entry.Name() == name && entry.Type().IsRegular() {
				found = true
				break
			}
		}
		if !found {
			m.findings = append(m.findings, FileFinding{Path: filepath.Join(dir, name), Reason: "missing_file"})
		}
	}
	for _, change := range m.inspectTree(o.Files, root) {
		o.emit(change)
	}
	for _, issue := range m.permissions {
		o.emit(issue)
	}
	for _, issue := range m.findings {
		o.emit(issue)
	}
	return len(o.out.Items) > 0, nil
}
