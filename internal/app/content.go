package app

import (
	"slices"
	"strings"
)

type FileFinding struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
	Name   string `json:"name,omitempty"`
}

func (f FileFinding) Message() string {
	if f.Name == "" {
		return f.Reason
	}
	return f.Reason + ": " + f.Name
}

func (t *contentType) matchesName(name string) bool {
	if t.Name != nil {
		return name == *t.Name
	}
	return t.pattern == nil || t.pattern.MatchString(name)
}

func (t *contentType) matches(name string) bool {
	if t.Kind == "folder" {
		return t.matchesName(name)
	}
	for _, ext := range t.Extensions {
		if stem, ok := strings.CutSuffix(name, "."+ext); ok && t.matchesName(stem) {
			return true
		}
	}
	return false
}

func (c *config) classify(parent, name string, dir bool) (string, string) {
	t := c.Types[parent]
	if t == nil {
		return "", ""
	}
	if key, ok := t.children[name]; ok {
		if (c.Types[key].Kind == "folder") != dir {
			return "", "wrong_kind"
		}
		return key, ""
	}
	match := ""
	for _, key := range t.Accepts {
		child := c.Types[key]
		if (child.Kind == "folder") == dir && child.matches(name) {
			if match != "" {
				return "", "ambiguous_type"
			}
			match = key
		}
	}
	if match == "" {
		return "", "no_matching_type"
	}
	return match, ""
}

func (o execution) inspectContents(root string, m *manifest) error {
	check := o.Command == "check" || o.Command == "doctor"
	err := o.walkSpace(root, m.Config, nil, func(e spaceEntry) error {
		if e.dir && e.key != "" && m.folders[e.rel] == "" {
			if err := m.includeFolder(e.rel, e.key); err != nil {
				return err
			}
		}
		if !check {
			return nil
		}
		delete(m.files, e.rel)
		if e.reason != "" {
			// inspectTree reports conflicts at required folder paths.
			if m.folders[e.rel] == "" {
				m.findings = append(m.findings, FileFinding{Path: e.rel, Reason: e.reason})
			}
			return nil
		}
		if e.dir || e.key == "" {
			return nil
		}
		required := m.Config.Types[e.key].markdown
		if required == nil {
			return nil
		}
		data, err := o.Files.ReadFile(e.path)
		if err != nil {
			return err
		}
		m.findings = append(m.findings, required.check(e.rel, data)...)
		return nil
	})
	if err != nil {
		return err
	}
	slices.Sort(m.Directories)
	if check {
		for _, rel := range sortedKeys(m.files) {
			m.findings = append(m.findings, FileFinding{Path: rel, Reason: "missing_file"})
		}
	}
	return nil
}
