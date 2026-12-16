package app

import (
	"fmt"
	"slices"

	"github.com/itzcull/spaces/internal/resource"
)

type config struct {
	Version     int                 `json:"version"`
	Name        string              `json:"name"`
	Description string              `json:"description,omitempty"`
	Layout      map[string]string   `json:"layout"`
	Spaces      map[string]struct{} `json:"spaces,omitempty"`
}

func resolveConfig(data []byte) (manifest, error) {
	c := config{Layout: map[string]string{"decisions": "decisions", "meetings": "meetings", "scratch": "scratch", "spaces": "spaces", "repos": "repos"}}
	m := manifest{Config: &c, Files: map[string]string{}}
	if err := decode(data, &c); err != nil {
		return m, err
	}
	if c.Version != 1 {
		return m, fmt.Errorf("unsupported version %d; install a compatible CLI", c.Version)
	}
	if !namePattern.MatchString(c.Name) {
		return m, fmt.Errorf("invalid name %q: start with a lowercase letter and use only a-z, 0-9 and hyphens; use --config with an explicit name for other directory names", c.Name)
	}
	for _, key := range sortedKeys(c.Layout) {
		p := c.Layout[key]
		if !namePattern.MatchString(key) || !resource.SafePath(p) || containsPath(".agents", resource.PathKey(p)) {
			return m, fmt.Errorf("invalid layout.%s: %s", key, p)
		}
		for _, other := range m.Directories {
			if containsPath(resource.PathKey(other), resource.PathKey(p)) || containsPath(resource.PathKey(p), resource.PathKey(other)) {
				return m, fmt.Errorf("overlapping layout.%s: %s and %s", key, p, other)
			}
		}
		m.Directories = append(m.Directories, p)
	}
	slices.Sort(m.Directories)
	for key := range c.Spaces {
		if !namePattern.MatchString(key) {
			return m, fmt.Errorf("invalid child name %s", key)
		}
	}
	return m, m.validate()
}
