package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/itzcull/spaces/internal/resource"
)

type config struct {
	Version     int                       `json:"version"`
	Name        string                    `json:"name"`
	Description string                    `json:"description,omitempty"`
	Layout      map[string]string         `json:"layout"`
	Conventions conventions               `json:"conventions"`
	Skills      map[string]skill          `json:"skills,omitempty"`
	Repos       map[string]RepositorySpec `json:"repos,omitempty"`
	Spaces      map[string]struct{}       `json:"spaces,omitempty"`
}
type conventions struct {
	Decisions struct {
		Filename string `json:"filename"`
		Template string `json:"template"`
		Skill    string `json:"skill"`
	} `json:"decisions"`
	Meetings struct {
		Filename string `json:"filename"`
	} `json:"meetings"`
}
type skill struct {
	Source string `json:"source"`
	Ref    string `json:"ref,omitempty"`
	Path   string `json:"path,omitempty"`
}
type RepositorySpec struct {
	URL         string `json:"url"`
	Branch      string `json:"branch"`
	Description string `json:"description,omitempty"`
	Purpose     string `json:"purpose,omitempty"`
}

func (c *config) meetingFilename(date, title string) (string, error) {
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return "", fmt.Errorf("expected a calendar date in YYYY-MM-DD format")
	}
	label := slug(title)
	if label == "" {
		return "", fmt.Errorf("provide a meeting title")
	}
	name := strings.NewReplacer("{date}", date, "{slug}", label).Replace(c.Conventions.Meetings.Filename)
	if !resource.SafePath(name) {
		return "", fmt.Errorf("unsafe meeting filename")
	}
	return name, nil
}

func (c *config) validateSources(root string, service Service) error {
	if _, err := c.decisionTemplate(service.Files, root, service.Templates); err != nil {
		return err
	}
	sources, err := c.sources()
	if err != nil {
		return err
	}
	for _, name := range sortedKeys(sources) {
		source := sources[name]
		if source.Ref != "" {
			continue
		}
		if _, err := source.local(root, service); err != nil {
			return fmt.Errorf("skill %s: %w", name, err)
		}
	}
	return nil
}

func resolveConfig(data []byte) (manifest, error) {
	c := config{Layout: map[string]string{"decisions": "decisions", "meetings": "meetings", "scratch": "scratch", "spaces": "spaces", "repos": "repos"}}
	d := &c.Conventions.Decisions
	d.Filename = "{number}-{slug}.md"
	d.Template = "builtin:decision"
	d.Skill = "builtin:spaces-decisions"
	c.Conventions.Meetings.Filename = "{date}-{slug}.md"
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
	for kind, pattern := range map[string]string{"decisions": d.Filename, "meetings": c.Conventions.Meetings.Filename} {
		sample := strings.NewReplacer("{date}", "2000-01-01", "{slug}", "example").Replace(pattern)
		if kind == "decisions" {
			if strings.Count(pattern, "{number}") != 1 {
				return m, fmt.Errorf("decisions.filename requires one {number}")
			}
			sample = strings.ReplaceAll(sample, "{number}", "001")
		}
		if strings.ContainsAny(sample, "{}/\\") || !resource.SafePath(sample) || !strings.HasSuffix(sample, ".md") || sample == ".md" {
			return m, fmt.Errorf("invalid %s.filename: %s", kind, pattern)
		}
	}
	if d.Template != "builtin:decision" && (!strings.HasPrefix(d.Template, "./") || !resource.SafePath(strings.TrimPrefix(d.Template, "./"))) {
		return m, fmt.Errorf("invalid conventions.decisions.template")
	}
	for key, r := range c.Repos {
		if !namePattern.MatchString(key) || !remoteOK(r.URL) || !validBranch(r.Branch) {
			return m, fmt.Errorf("invalid repos.%s: expected safe name, credential-free URL and branch", key)
		}
	}
	for key := range c.Spaces {
		if !namePattern.MatchString(key) {
			return m, fmt.Errorf("invalid child name %s", key)
		}
	}
	if _, err := c.sources(); err != nil {
		return m, err
	}
	return m, m.validate()
}
