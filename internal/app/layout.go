package app

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

type environment map[string]string

type config struct {
	Version     int                     `json:"version"`
	Name        string                  `json:"name"`
	Description string                  `json:"description,omitempty"`
	Root        string                  `json:"root"`
	Metadata    map[string]string       `json:"metadata,omitzero"`
	Environment environment             `json:"environment,omitzero"`
	Imports     map[string]typeImport   `json:"imports,omitempty"`
	NamingRules map[string]string       `json:"namingRules,omitzero"`
	Types       map[string]*contentType `json:"types"`
	Exclude     []string                `json:"exclude,omitzero"`
	paths       map[string]string
}

type contentType struct {
	Kind       string                  `json:"kind"`
	MaxMode    *string                 `json:"maxMode,omitempty"`
	Name       *string                 `json:"name,omitempty"`
	NamingRule json.RawMessage         `json:"namingRule,omitempty"`
	Requires   json.RawMessage         `json:"requires,omitempty"`
	Accepts    []string                `json:"accepts,omitzero"`
	Extensions []string                `json:"extensions,omitzero"`
	Templates  map[string]fileTemplate `json:"templates,omitzero"`

	modeLimit     fs.FileMode
	ruleKey       string
	pattern       *regexp.Regexp
	children      map[string]string
	requiredNames map[string]string
	markdown      *requirements
}

func (t *contentType) managed() bool { return t.Accepts != nil || t.children != nil }

type requirements struct {
	Fields   []string `json:"fields,omitempty"`
	Sections []string `json:"sections,omitempty"`
}

type fileTemplate struct {
	Source   string `json:"source"`
	Filename string `json:"filename"`
}

var variablePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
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

func compileNamingRule(expression string) (*regexp.Regexp, error) {
	if expression == "" {
		return nil, fmt.Errorf("empty naming rule")
	}
	if _, err := regexp.Compile(expression); err != nil {
		return nil, err
	}
	return regexp.Compile(`\A(?:` + expression + `)\z`)
}

func (t *contentType) resolveNamingRule(rules map[string]*regexp.Regexp) (*regexp.Regexp, error) {
	data := t.NamingRule
	if data[0] == '"' {
		var expression string
		if err := json.Unmarshal(data, &expression); err != nil {
			return nil, err
		}
		return compileNamingRule(expression)
	}

	var ref struct {
		Pointer string `json:"$ref"`
	}
	if err := decode(data, &ref); err != nil {
		return nil, fmt.Errorf("expected an expression or a $ref object: %w", err)
	}
	key, ok := strings.CutPrefix(ref.Pointer, "#/namingRules/")
	if !ok || !namePattern.MatchString(key) {
		return nil, fmt.Errorf("expected $ref of the form #/namingRules/<key>, got %q", ref.Pointer)
	}
	t.ruleKey = key
	pattern := rules[key]
	if pattern == nil {
		return nil, fmt.Errorf("unknown naming rule %q", key)
	}
	return pattern, nil
}

func (t *contentType) parse(rules map[string]*regexp.Regexp) error {
	switch {
	case t.Name != nil && t.NamingRule != nil:
		return fmt.Errorf("cannot use name and namingRule together")
	case t.Name != nil && *t.Name == "":
		return fmt.Errorf("name must not be empty")
	case t.NamingRule != nil:
		pattern, err := t.resolveNamingRule(rules)
		if err != nil {
			return fmt.Errorf("namingRule: %w", err)
		}
		t.pattern = pattern
	}
	if t.MaxMode != nil {
		if t.Kind != "folder" {
			return fmt.Errorf("maxMode applies only to folders")
		}
		mode, err := strconv.ParseUint(*t.MaxMode, 8, 9)
		if err != nil || len(*t.MaxMode) != 4 || (*t.MaxMode)[0] != '0' {
			return fmt.Errorf("maxMode: expected a leading zero and three octal digits")
		}
		t.modeLimit = fs.FileMode(mode)
	}
	switch t.Kind {
	case "folder":
		if t.Extensions != nil || t.Templates != nil {
			return fmt.Errorf("extensions and templates apply only to files")
		}
		if t.Requires != nil {
			if err := decode(t.Requires, &t.children); err != nil {
				return fmt.Errorf("requires: expected child names mapped to types: %w", err)
			}
		}
		return uniqueValues("accepts", t.Accepts)
	case "file":
		if t.Accepts != nil {
			return fmt.Errorf("accepts applies only to folders")
		}
	default:
		return fmt.Errorf("kind must be file or folder")
	}
	if len(t.Extensions) == 0 {
		return fmt.Errorf("provide extensions")
	}
	if err := uniqueValues("extensions", t.Extensions); err != nil {
		return err
	}
	for _, ext := range t.Extensions {
		if !extensionPattern.MatchString(ext) {
			return fmt.Errorf("invalid extension %q", ext)
		}
	}
	if t.Requires != nil {
		r := &requirements{}
		if err := decode(t.Requires, r); err != nil {
			return fmt.Errorf("requires: %w", err)
		}
		t.markdown = r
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

func (c *config) validateEnvironment() error {
	for _, key := range sortedKeys(c.Environment) {
		if !variablePattern.MatchString(key) {
			return fmt.Errorf("environment: invalid variable name %q", key)
		}
		switch key {
		case "SPACE_ROOT", "SPACE_NAME", "HOME":
			return fmt.Errorf("environment: reserved variable %q", key)
		}
		if strings.ContainsRune(c.Environment[key], 0) {
			return fmt.Errorf("environment.%s: NUL is not allowed", key)
		}
	}
	return nil
}

func (c *config) compileRules() (map[string]*regexp.Regexp, error) {
	rules := make(map[string]*regexp.Regexp, len(c.NamingRules))
	for _, key := range sortedKeys(c.NamingRules) {
		if !namePattern.MatchString(key) {
			return nil, fmt.Errorf("invalid naming rule key %q", key)
		}
		pattern, err := compileNamingRule(c.NamingRules[key])
		if err != nil {
			return nil, fmt.Errorf("namingRules.%s: %w", key, err)
		}
		rules[key] = pattern
	}

	return rules, nil
}

func (c *config) parseType(key string, rules map[string]*regexp.Regexp) error {
	if !namePattern.MatchString(key) {
		return fmt.Errorf("invalid type name %q", key)
	}
	if err := c.Types[key].parse(rules); err != nil {
		return fmt.Errorf("types.%s: %w", key, err)
	}
	return nil
}

func (c *config) checkReferences(priority ...string) ([]string, error) {
	active, done := map[string]bool{}, map[string]bool{}
	var chain []string
	var visit func(string) error
	visit = func(key string) error {
		if done[key] {
			return nil
		}
		chain = append(chain, key)
		if active[key] {
			return fmt.Errorf("required folder cycle at types.%s", key)
		}
		active[key] = true
		t := c.Types[key]
		for _, child := range t.Accepts {
			if c.Types[child] == nil {
				return fmt.Errorf("types.%s.accepts: unknown type %q", key, child)
			}
		}
		t.requiredNames = make(map[string]string, len(t.children))
		for _, name := range sortedKeys(t.children) {
			if !resource.SafePath(name) || strings.Contains(name, "/") {
				return fmt.Errorf("types.%s.requires: unsafe child name %q", key, name)
			}
			id := resource.PathKey(name)
			if t.requiredNames[id] != "" {
				return fmt.Errorf("types.%s.requires: same path %q", key, name)
			}
			t.requiredNames[id] = name
			child := t.children[name]
			typ := c.Types[child]
			if typ == nil {
				return fmt.Errorf("types.%s.requires: unknown type %q", key, child)
			}
			if !typ.matches(name) {
				return fmt.Errorf("types.%s.requires: %s does not match %s", key, name, child)
			}
			if err := visit(child); err != nil {
				return fmt.Errorf("types.%s.requires.%s -> %w", key, name, err)
			}
		}
		chain = chain[:len(chain)-1]
		delete(active, key)
		done[key] = true
		return nil
	}
	for _, key := range append(priority, sortedKeys(c.Types)...) {
		if err := visit(key); err != nil {
			return chain, err
		}
	}
	return nil, nil
}

// Only named requirements can create paths. Accepted folders contribute
// their own requirements when a scan finds an instance.
func (m *manifest) includeFolder(path, key string) error {
	m.folders[path] = key
	c := m.Config
	t := c.Types[key]
	for _, name := range sortedKeys(t.children) {
		rel := filepath.Join(path, name)
		if c.excluded(rel) {
			continue
		}
		// A finite type graph can still expand exponentially.
		if len(m.folders)+len(m.files) >= 100000 || len(rel) > 4096 {
			return fmt.Errorf("required structure too large at %q", rel)
		}
		child := t.children[name]
		if c.Types[child].Kind == "file" {
			m.files[rel] = child
			continue
		}
		c.paths[rel] = rel
		m.Directories = append(m.Directories, rel)
		if err := m.includeFolder(rel, child); err != nil {
			return err
		}
	}
	return nil
}

func (c *config) layout(previous map[string]string) map[string]string {
	paths := make(map[string]string, len(c.paths))
	for path := range c.paths {
		paths[path] = path
	}
	for id, path := range previous {
		if id != path && c.paths[path] != "" {
			delete(paths, path)
			paths[id] = path
		}
	}
	return paths
}

func validateLayout(paths map[string]string) error {
	seen := map[string]string{}
	for _, key := range sortedKeys(paths) {
		p := paths[key]
		if !resource.SafePath(key) || !resource.SafePath(p) {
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
	return resolve(data, "", nil)
}

func resolve(data []byte, root string, files ResourceReader) (manifest, error) {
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
	if err := uniqueValues("exclude", c.Exclude); err != nil {
		return m, err
	}
	for _, p := range c.Exclude {
		if !resource.SafePath(p) {
			return m, fmt.Errorf("unsafe exclude path %q", p)
		}
	}
	for _, key := range sortedKeys(c.Metadata) {
		if !namePattern.MatchString(key) || strings.ContainsRune(c.Metadata[key], 0) {
			return m, fmt.Errorf("metadata.%q: expected a type key and a string without NUL", key)
		}
	}
	if err := c.validateEnvironment(); err != nil {
		return m, err
	}
	if len(c.Types) == 0 {
		return m, fmt.Errorf("provide local types")
	}
	if c.Imports != nil {
		if files == nil {
			return m, fmt.Errorf("imports require an existing space; add them after init or adopt")
		}
		if err := c.expandImports(root, files); err != nil {
			return m, err
		}
	}
	rules, err := c.compileRules()
	if err != nil {
		return m, err
	}
	for _, key := range sortedKeys(c.Types) {
		if err := c.parseType(key, rules); err != nil {
			return m, err
		}
	}
	folder := c.Types[c.Root]
	if folder == nil || folder.Kind != "folder" {
		return m, fmt.Errorf("root must name a folder type")
	}
	if !folder.matches(c.Name) {
		return m, fmt.Errorf("space name %q does not match root type %s", c.Name, c.Root)
	}
	if _, err := c.checkReferences(); err != nil {
		return m, err
	}
	c.paths = map[string]string{}
	m.folders = map[string]string{}
	m.files = map[string]string{}
	if err := m.includeFolder(".", c.Root); err != nil {
		return m, err
	}
	slices.Sort(m.Directories)
	return m, nil
}
