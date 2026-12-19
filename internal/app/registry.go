package app

import (
	"encoding/json"
	"fmt"
	"slices"
)

type catalogue struct {
	Version int               `json:"version"`
	Spaces  []string          `json:"spaces"`
	Types   map[string]string `json:"types"`
}

func catalogueItem(read func(string) ([]byte, error), name, kind string) (json.RawMessage, error) {
	if read == nil {
		return nil, fmt.Errorf("no registry configured")
	}
	index, err := read("registry/registry.json")
	if err != nil {
		return nil, err
	}
	var c catalogue
	if err := decode(index, &c); err != nil {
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
