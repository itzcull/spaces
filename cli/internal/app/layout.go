package app

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/itzcull/spaces/internal/resource"
)

type config struct {
	foldersByPath map[string]folder
	Version       int                    `json:"version"`
	Name          string                 `json:"name"`
	Description   string                 `json:"description,omitempty"`
	Folders       map[string]folder      `json:"folders"`
	ContentTypes  map[string]contentType `json:"contentTypes,omitzero"`
	Exclude       []string               `json:"exclude,omitzero"`
}

type folder struct {
	Path       string   `json:"path"`
	Accepts    []string `json:"accepts"`
	Subfolders bool     `json:"subfolders,omitempty"`
}

type contentType struct {
	filename   *regexp.Regexp
	Extensions []string                `json:"extensions"`
	Name       string                  `json:"name"`
	Requires   *requirements           `json:"requires,omitempty"`
	Templates  map[string]fileTemplate `json:"templates,omitempty"`
}

type requirements struct {
	Fields   []string `json:"fields,omitempty"`
	Sections []string `json:"sections,omitempty"`
}

type fileTemplate struct {
	Source   string `json:"source"`
	Filename string `json:"filename"`
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var extensionPattern = regexp.MustCompile(`^[A-Za-z0-9]+(\.[A-Za-z0-9]+)*$`)
var filenamePattern = regexp.MustCompile(`^([^{}/\\\x00-\x1f\x7f-\x9f]|\{(date|slug|number)\})+$`)

func uniqueValues(field string, values []string) error {
	seen := map[string]bool{}
	for _, v := range values {
		if v == "" || seen[v] {
			return fmt.Errorf("%s: empty or repeated value %q", field, v)
		}
		seen[v] = true
	}
	return nil
}

func requiredNames(field string, names []string) error {
	if names != nil && len(names) == 0 {
		return fmt.Errorf("requires.%s must not be empty", field)
	}
	return uniqueValues("requires."+field, names)
}

func (t *contentType) validate() error {
	if len(t.Extensions) == 0 || t.Name == "" {
		return fmt.Errorf("provide extensions and a name regex")
	}
	if err := uniqueValues("extensions", t.Extensions); err != nil {
		return err
	}
	for _, ext := range t.Extensions {
		if !extensionPattern.MatchString(ext) {
			return fmt.Errorf("invalid extension %q", ext)
		}
	}
	if _, err := regexp.Compile(t.Name); err != nil {
		return fmt.Errorf("name: %w", err)
	}
	pattern, err := regexp.Compile(`\A(?:` + t.Name + `)\z`)
	if err != nil {
		return fmt.Errorf("name: %w", err)
	}
	t.filename = pattern
	if r := t.Requires; r != nil {
		if !slices.Equal(t.Extensions, []string{"md"}) {
			return fmt.Errorf("requires only applies to Markdown (md)")
		}
		if len(r.Fields)+len(r.Sections) == 0 {
			return fmt.Errorf("requires: provide nonempty fields or sections")
		}
		if err := requiredNames("fields", r.Fields); err != nil {
			return err
		}
		if err := requiredNames("sections", r.Sections); err != nil {
			return err
		}
	}
	if t.Templates != nil && len(t.Templates) == 0 {
		return fmt.Errorf("templates must not be empty")
	}
	for _, key := range sortedKeys(t.Templates) {
		template := t.Templates[key]
		if !namePattern.MatchString(key) || !resource.SafePath(template.Source) || !filenamePattern.MatchString(template.Filename) {
			return fmt.Errorf("templates.%s: expected a valid name, safe source %q and filename pattern %q", key, template.Source, template.Filename)
		}
	}
	return nil
}

func (c *config) layout() map[string]string {
	paths := make(map[string]string, len(c.Folders))
	for k, f := range c.Folders {
		paths[k] = f.Path
	}
	return paths
}

func validateLayout(paths map[string]string) error {
	seen := map[string]string{}
	for _, key := range sortedKeys(paths) {
		p := paths[key]
		if !namePattern.MatchString(key) || p != "." && !resource.SafePath(p) {
			return fmt.Errorf("invalid folder %q or unsafe path %q", key, p)
		}
		id := resource.PathKey(p)
		if other, ok := seen[id]; ok {
			return fmt.Errorf("folders %q and %q have the same path %q", other, key, p)
		}
		seen[id] = key
	}
	return nil
}

func (c *config) excluded(path string) bool {
	key := resource.PathKey(path)
	for _, p := range c.Exclude {
		if containsPath(resource.PathKey(p), key) {
			return true
		}
	}
	return false
}

func Resolve(data []byte) (manifest, error) {
	var c config
	m := manifest{Config: &c}
	if err := decode(data, &c); err != nil {
		return m, err
	}
	if c.Version != 1 {
		return m, fmt.Errorf("expected version 1, got %d", c.Version)
	}
	if !namePattern.MatchString(c.Name) {
		return m, fmt.Errorf("invalid name %q: start with a lowercase letter and use only a-z, 0-9 and hyphens", c.Name)
	}
	if c.Folders == nil {
		return m, fmt.Errorf("folders is required")
	}
	if err := validateLayout(c.layout()); err != nil {
		return m, err
	}
	if err := uniqueValues("exclude", c.Exclude); err != nil {
		return m, err
	}
	for _, p := range c.Exclude {
		if !resource.SafePath(p) {
			return m, fmt.Errorf("unsafe exclude path %q", p)
		}
	}
	for _, key := range sortedKeys(c.ContentTypes) {
		if !namePattern.MatchString(key) {
			return m, fmt.Errorf("invalid content type name %q", key)
		}
		typ := c.ContentTypes[key]
		if err := typ.validate(); err != nil {
			return m, fmt.Errorf("contentTypes.%s: %w", key, err)
		}
		c.ContentTypes[key] = typ
	}
	c.foldersByPath = make(map[string]folder, len(c.Folders))
	for _, key := range sortedKeys(c.Folders) {
		f := c.Folders[key]
		if f.Accepts == nil {
			return m, fmt.Errorf("folders.%s.accepts is required", key)
		}
		if err := uniqueValues("folders."+key+".accepts", f.Accepts); err != nil {
			return m, err
		}
		for _, name := range f.Accepts {
			if _, ok := c.ContentTypes[name]; !ok {
				return m, fmt.Errorf("folders.%s.accepts: unknown content type %q", key, name)
			}
		}
		c.foldersByPath[resource.PathKey(f.Path)] = f
		if f.Path != "." && !c.excluded(f.Path) {
			m.Directories = append(m.Directories, f.Path)
		}
	}
	slices.Sort(m.Directories)
	return m, nil
}
