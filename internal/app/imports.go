package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

type typeImport struct {
	Types   []string `json:"types"`
	URL     *string  `json:"url,omitempty"`
	Release string   `json:"release"`
	SHA256  string   `json:"sha256"`
}

type typeBundle struct {
	Version     int                     `json:"version"`
	Release     string                  `json:"release"`
	Types       map[string]*contentType `json:"types"`
	NamingRules map[string]string       `json:"namingRules,omitempty"`
}

type ImportError struct {
	Source, Chain string
	cause         error
}

func (e *ImportError) Unwrap() error { return e.cause }

func (e *ImportError) Error() string {
	return fmt.Sprintf("%s (%s): %v", e.Chain, e.Source, e.cause)
}

var releasePattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

func (pin typeImport) validate() error {
	if len(pin.Types) == 0 {
		return fmt.Errorf("select at least one key in types")
	}
	if err := uniqueValues("types", pin.Types); err != nil {
		return err
	}
	if !releasePattern.MatchString(pin.Release) {
		return fmt.Errorf("expected an exact major.minor.patch release")
	}
	if !digestPattern.MatchString(pin.SHA256) {
		return fmt.Errorf("expected a lowercase sha256 digest")
	}
	if pin.URL != nil {
		u, err := url.Parse(*pin.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return fmt.Errorf("expected an HTTPS source URL without credentials")
		}
	}
	return nil
}

func (c *config) expandImports(root string, files ResourceReader) error {
	for _, alias := range sortedKeys(c.Imports) {
		pin := c.Imports[alias]
		if !namePattern.MatchString(alias) {
			return fail(InvalidImport, "%w", &ImportError{
				Source: filepath.Join(root, resource.Declaration), Chain: fmt.Sprintf("imports.%q", alias),
				cause: fmt.Errorf("invalid import alias %q", alias),
			})
		}
		path := ".spaces/types/" + alias + ".json"
		source := filepath.Join(root, path)
		problem := &ImportError{Source: source, Chain: "imports." + alias}
		bundle, err := pin.load(files, root, path)
		if err == nil {
			err = bundle.register(c, alias+"-", pin.Types, problem)
		}
		if err != nil {
			problem.cause = err
			return fail(InvalidImport, "%w", problem)
		}
	}
	// Historical snapshots must not depend on a later version of the bundle.
	c.Imports = nil
	return nil
}

func (pin typeImport) load(files ResourceReader, root, path string) (*config, error) {
	if err := pin.validate(); err != nil {
		return nil, err
	}
	info, err := files.Checked(root, path)
	if err != nil {
		return nil, err
	}
	if info == nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file")
	}
	if info.Size() > 1<<20 {
		return nil, fmt.Errorf("bundle too large (maximum 1 MiB)")
	}
	data, err := files.ReadFile(filepath.Join(root, path))
	if err != nil {
		return nil, err
	}
	return pin.parse(data)
}

func (pin typeImport) parse(data []byte) (*config, error) {
	if len(data) > 1<<20 {
		return nil, fmt.Errorf("bundle too large (maximum 1 MiB)")
	}
	if resource.Digest(data) != pin.SHA256 {
		return nil, fmt.Errorf("digest mismatch; review the local copy and sha256")
	}
	var b typeBundle
	if err := decode(data, &b); err != nil {
		return nil, err
	}
	if b.Version != 1 || b.Release != pin.Release {
		return nil, fmt.Errorf("expected bundle version 1 and release %s", pin.Release)
	}
	if err := b.checkLimits(); err != nil {
		return nil, err
	}
	return &config{Types: b.Types, NamingRules: b.NamingRules}, nil
}

func (b typeBundle) checkLimits() error {
	if len(b.Types)+len(b.NamingRules) > 1000 {
		return fmt.Errorf("bundle exceeds 1000 definitions")
	}
	for _, key := range sortedKeys(b.NamingRules) {
		if len(b.NamingRules[key]) > 4096 {
			return fmt.Errorf("namingRules.%s: expression exceeds 4 KiB", key)
		}
	}
	for _, key := range sortedKeys(b.Types) {
		t := b.Types[key]
		if t.Templates != nil {
			return fmt.Errorf("types.%s: templates are not allowed in bundles", key)
		}
		var expression string
		if len(t.NamingRule) > 0 && t.NamingRule[0] == '"' && json.Unmarshal(t.NamingRule, &expression) == nil && len(expression) > 4096 {
			return fmt.Errorf("types.%s: expression exceeds 4 KiB", key)
		}
	}
	return nil
}

func (b *config) register(c *config, prefix string, selected []string, problem *ImportError) error {
	compiled, err := b.compileRules()
	if err != nil {
		return err
	}
	parents := map[string]string{}
	rules := map[string]bool{}
	var visit func(string, string) error
	visit = func(key, parent string) error {
		if _, seen := parents[key]; seen {
			return nil
		}
		if !namePattern.MatchString(key) {
			return fmt.Errorf("invalid type key %q", key)
		}
		parents[key] = parent
		t := b.Types[key]
		if t == nil {
			problem.trace(parents, key)
			return fmt.Errorf("unknown type %q", key)
		}
		if err := b.parseType(key, compiled); err != nil {
			problem.trace(parents, key)
			if t.ruleKey != "" && compiled[t.ruleKey] == nil {
				problem.Chain += " -> namingRules." + t.ruleKey
			}
			return err
		}
		if c.Types[prefix+key] != nil {
			problem.trace(parents, key)
			return fmt.Errorf("type collision at %s; choose another alias", prefix+key)
		}
		if rule := t.ruleKey; rule != "" && !rules[rule] {
			if _, exists := c.NamingRules[prefix+rule]; exists {
				problem.trace(parents, key)
				problem.Chain += " -> namingRules." + rule
				return fmt.Errorf("naming rule collision at %s; choose another alias", prefix+rule)
			}
			if c.NamingRules == nil {
				c.NamingRules = map[string]string{}
			}
			c.NamingRules[prefix+rule] = b.NamingRules[rule]
			rules[rule] = true
		}
		for _, name := range sortedKeys(t.children) {
			if err := visit(t.children[name], key); err != nil {
				return err
			}
		}
		for _, child := range t.Accepts {
			if err := visit(child, key); err != nil {
				return err
			}
		}
		c.Types[prefix+key] = t.prefixed(prefix)
		return nil
	}
	for _, key := range selected {
		if err := visit(key, ""); err != nil {
			return err
		}
	}
	for _, key := range sortedKeys(b.Types) {
		if _, seen := parents[key]; !seen {
			if err := b.parseType(key, compiled); err != nil {
				problem.Chain += " -> types." + key
				return err
			}
		}
	}
	// An unused type can lead into the same cycle as a selected type.
	chain, err := b.checkReferences(sortedKeys(parents)...)
	if err != nil {
		problem.trace(parents, chain...)
	}
	return err
}

// Only required children form cycles, but the path from the selected type
// to a cycle can also pass through accepted folders.
func (e *ImportError) trace(parents map[string]string, chain ...string) {
	var ancestors []string
	for key := parents[chain[0]]; key != ""; key = parents[key] {
		ancestors = append(ancestors, key)
	}
	slices.Reverse(ancestors)
	e.Chain += " -> types." + strings.Join(append(ancestors, chain...), " -> types.")
}

func (t contentType) prefixed(prefix string) *contentType {
	t.Accepts = slices.Clone(t.Accepts)
	for i, key := range t.Accepts {
		t.Accepts[i] = prefix + key
	}
	if t.children != nil {
		children := map[string]string{}
		for name, key := range t.children {
			children[name] = prefix + key
		}
		t.Requires, _ = json.Marshal(children)
		t.children = nil
	}
	if t.ruleKey != "" {
		t.NamingRule, _ = json.Marshal(map[string]string{"$ref": "#/namingRules/" + prefix + t.ruleKey})
	}
	return &t
}
