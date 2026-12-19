package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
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

type registryEntry struct {
	name, release, source string
	data                  json.RawMessage
}

var githubSelector = regexp.MustCompile(`^([a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_-][a-zA-Z0-9._-]{0,99})(?:/([a-z][a-z0-9-]*))?#([a-f0-9]{40}|v[0-9]+\.[0-9]+\.[0-9]+)$`)

func (o execution) registryItem(selector, kind string) (registryEntry, error) {
	var item registryEntry
	source := RegistrySource{Read: o.Registry}
	item.name = selector
	if strings.ContainsAny(selector, "/#") {
		if len(selector) > 512 {
			return item, fmt.Errorf("registry selector exceeds 512 bytes")
		}
		parts := githubSelector.FindStringSubmatch(selector)
		if len(parts) == 0 || (parts[2] == "") != (kind == "list") || o.OpenGitHub == nil {
			return item, fmt.Errorf("expected OWNER/REPO[/NAME]#COMMIT or #vX.Y.Z")
		}
		var err error
		source, err = o.OpenGitHub(parts[1], parts[3])
		if err != nil {
			return item, err
		}
		item.name = parts[2]
	} else if (kind == "list") != (selector == "") {
		return item, fmt.Errorf("expected a registry item or OWNER/REPO#COMMIT for list")
	}
	var c catalogue
	return c.item(source, item.name, kind)
}

func (c *catalogue) item(source RegistrySource, name, kind string) (registryEntry, error) {
	item := registryEntry{name: name}
	if source.Read == nil {
		return item, fmt.Errorf("no registry configured")
	}
	path := "registry/registry.json"
	data, err := source.Read(path)
	if err != nil {
		return item, err
	}
	if err := c.parse(data); err != nil {
		return item, err
	}
	if name != "" {
		switch {
		case kind != "type" && slices.Contains(c.Spaces, name):
			path = "registry/spaces/" + name + "/spaces.json"
		case kind != "space" && c.Types[name] != "":
			item.release = c.Types[name]
			path = "registry/types/" + name + "/" + item.release + ".json"
		default:
			return item, fmt.Errorf("unknown registry item %q for this command", name)
		}
		data, err = source.Read(path)
		if err != nil {
			return item, err
		}
		if kind == "show" {
			var raw json.RawMessage
			if err := decode(data, &raw); err != nil {
				return item, err
			}
		}
	}
	if source.BaseURL != "" {
		item.source = source.BaseURL + path
	}
	item.data = data
	return item, nil
}

func (c *catalogue) parse(index []byte) error {
	if err := decode(index, c); err != nil {
		return err
	}
	if c.Version != 1 || c.Spaces == nil || c.Types == nil {
		return fmt.Errorf("invalid registry catalogue")
	}
	if err := uniqueValues("spaces", c.Spaces); err != nil {
		return err
	}
	for _, key := range c.Spaces {
		if !namePattern.MatchString(key) || c.Types[key] != "" {
			return fmt.Errorf("invalid or ambiguous space %q", key)
		}
	}
	for key, release := range c.Types {
		if !namePattern.MatchString(key) || !releasePattern.MatchString(release) {
			return fmt.Errorf("invalid type release for %q", key)
		}
	}
	for key := range c.RequiredFiles {
		if !slices.Contains(c.Spaces, key) {
			return fmt.Errorf("unknown space in requiredFiles: %q", key)
		}
	}
	return nil
}

// A pinned check uses neither the target's declaration nor its migration history.
func (o execution) checkDefinition(root string) (bool, error) {
	var c catalogue
	item, err := c.item(RegistrySource{Read: o.Registry}, o.Definition, "space")
	if err != nil {
		return false, err
	}
	o.out.Root = root
	o.out.Source = "registry/spaces/" + o.Definition + "/spaces.json"
	m, err := Resolve(item.data)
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
