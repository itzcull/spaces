package main

import (
	"errors"
	"fmt"
	"github.com/itzcull/spaces/internal/resource"
	"io/fs"
	"path/filepath"
	"strings"
)

// Host declarations have no space.json marker for filesystem checks to find.
func (o execution) protectChildren(root string, m manifest) error {
	for _, entry := range o.registry {
		if entry.Manifest == nil && (len(entry.Declaration) == 0 || string(entry.Declaration) == "null") {
			continue
		}
		child, err := o.Locations.Canonical(entry.Root)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, child)
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			continue
		}
		boundary := resource.PathKey(rel)
		conflict := func(p string) bool { return containsPath(boundary, resource.PathKey(p)) }
		blocked := func(p string) bool { return conflict(p) || containsPath(resource.PathKey(p), boundary) }
		if m.Config != nil {
			if blocked(".spaces") || blocked(".agents") || blocked(m.Config.Layout["decisions"]) || blocked(m.Config.Layout["repos"]) {
				return fmt.Errorf("protected host space: %s", child)
			}
		}
		for _, p := range m.Directories {
			if conflict(p) {
				return &pathConflict{p}
			}
		}
		for p := range m.Files {
			if blocked(p) {
				return &pathConflict{p}
			}
		}
		for _, version := range m.Migrations {
			for _, op := range version {
				if blocked(op.From) || blocked(op.To) {
					return fail(migrationEndpoint, "refusing to move host space: %s", child)
				}
			}
		}
	}
	return nil
}

type childLocationError struct {
	path  string
	cause error
}

func (e *childLocationError) Error() string { return e.cause.Error() }
func (e *childLocationError) Unwrap() error { return e.cause }

type node struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Parent     string `json:"parent,omitempty"`
	Missing    bool   `json:"missing,omitempty"`
	item       registration
	configPath string
}

func (n node) children(files Files, c *config) ([]node, error) {
	var children []node
	if c == nil || len(c.Spaces) == 0 {
		return nil, nil
	}
	base := c.Layout["spaces"]
	if _, err := files.Checked(n.Path, base); err != nil {
		return nil, err
	}
	for _, key := range sortedKeys(c.Spaces) {
		child := node{Name: key, Parent: n.Path, Path: filepath.Join(n.Path, base, key)}
		info, err := files.Lookup(child.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			child.Missing = true
		case err != nil || !info.IsDir():
			return nil, &childLocationError{child.Path, fmt.Errorf("unsafe child location: %s", child.Path)}
		default:
			file, err := files.Lookup(filepath.Join(child.Path, "space.json"))
			if err != nil || !file.Mode().IsRegular() {
				return nil, &childLocationError{child.Path, fmt.Errorf("occupied child location %s; review and adopt it explicitly", child.Path)}
			}
		}
		children = append(children, child)
	}
	return children, nil
}

func (o execution) forRoot(command, configPath string) execution {
	return execution{Service: o.Service, registry: o.registry, Request: Request{Command: command, ConfigPath: configPath}, out: &Report{}}
}

func (o execution) tree(roots []node) (bool, error) {
	var nodes []node
	seen := map[string]bool{}
	var physical []fs.FileInfo
	var visit func(node) error
	visit = func(n node) error {
		key := resource.PathKey(n.Path)
		if seen[key] {
			return fmt.Errorf("repeated space %s", n.Path)
		}
		seen[key] = true
		if n.Parent != "" {
			_, registered, err := o.resolveTarget(o.registry, n.Path)
			if err != nil {
				return err
			}
			if registered.Manifest != nil || len(registered.Declaration) > 0 && string(registered.Declaration) != "null" {
				return fmt.Errorf("host-defined child %s; manage this root separately", n.Path)
			}
		}
		if !n.Missing {
			info, err := o.Locations.Stat(n.Path)
			if err != nil {
				return err
			}
			for _, prior := range physical {
				if o.Locations.SameFile(prior, info) {
					return fmt.Errorf("repeated physical space %s", n.Path)
				}
			}
			physical = append(physical, info)
		}
		if n.Missing {
			nodes = append(nodes, n)
			return nil
		}
		m, err := loadManifest(n.Path, n.item, o.forRoot("inspect", n.configPath))
		if err != nil {
			return err
		}
		if m.Config != nil {
			if n.Parent != "" && m.Config.Name != n.Name {
				return fmt.Errorf("child %s declares a different name: %s", n.Path, m.Config.Name)
			}
			n.Name = m.Config.Name
		} else if n.Name == "" {
			n.Name = filepath.Base(n.Path)
		}
		nodes = append(nodes, n)
		children, err := n.children(o.Files, m.Config)
		if err != nil {
			return err
		}
		for _, child := range children {
			if err := visit(child); err != nil {
				if o.out.Root == "" {
					o.out.Root = child.Path
				}
				return fail(childConflict, "%w", err)
			}
		}
		return nil
	}
	for _, n := range roots {
		if err := visit(n); err != nil {
			o.out.Phase = "discovery"
			if o.out.Root == "" {
				o.out.Root = n.Path
			}
			return false, err
		}
	}
	if o.Command == "list" {
		for _, n := range nodes {
			o.emit(n)
		}
		return false, nil
	}
	if o.Command == "sync" {
		for _, n := range nodes {
			if n.Missing {
				continue
			}
			probe := o.forRoot("plan", n.configPath)
			probe.preflight = true
			if _, err := probe.execute(n.Path, n.item); err != nil {
				o.out.Root = n.Path
				o.out.Phase = "preflight"
				return false, fmt.Errorf("preflight %s: %w", n.Path, err)
			}
		}
	}
	drift := false
	for i, n := range nodes {
		step := o.forRoot(o.Command, n.configPath)
		step.out.Root = n.Path
		o.emit(step.out)
		if n.Missing && o.Command == "check" {
			step.out.Drift = true
			step.out.Items = append(step.out.Items, n)
			drift = true
			continue
		}
		if n.Missing && o.Command == "plan" {
			if err := step.previewChild(n); err != nil {
				return false, err
			}
			continue
		}
		if n.Missing {
			step.Command = "init"
		}
		stepDrift, err := step.execute(n.Path, n.item)
		step.out.Drift, step.out.Err = stepDrift, err
		o.out.Changed = o.out.Changed || step.out.Changed
		if err != nil {
			o.out.Root = n.Path
			o.out.Phase = "execution"
			for _, next := range nodes[i+1:] {
				o.out.NotProcessed = append(o.out.NotProcessed, next.Path)
			}
			if len(o.out.NotProcessed) == 0 {
				return false, fmt.Errorf("%s: %w", n.Path, err)
			}
			return false, fmt.Errorf("%s: %w; not processed: %s", n.Path, err, strings.Join(o.out.NotProcessed, ", "))
		}
		drift = drift || stepDrift
	}
	return drift, nil
}

func (o execution) previewChild(n node) error {
	data, err := o.initialDeclaration(n.Path)
	if err != nil {
		return err
	}
	m, err := o.Templates.Resolve(data)
	if err != nil {
		return err
	}
	o.emit(n)
	// Init writes the declaration and snapshot before syncing the managed resources.
	metadata := manifest{Files: map[string]string{"space.json": string(data), snapshotPath: string(pretty(m.Config))}}
	for _, path := range []string{"space.json", snapshotPath} {
		change{status: "create", path: path}.report(n.Path, metadata, o)
	}
	_, err = o.apply(n.Path, m)
	return err
}

func (o execution) doctor(root string, item registration) (bool, error) {
	report := func(path, severity, reason, action string) {
		o.emit(Diagnostic{path, severity, reason, action})
	}
	missing := false
	probe := o.forRoot("doctor", o.ConfigPath)
	m, err := loadManifest(root, item, probe)
	if err != nil {
		report(root, "error", err.Error(), "review the declaration")
		return false, err
	}
	if c := m.Config; c != nil {
		children, err := (node{Path: root}).children(o.Files, c)
		if err != nil {
			report(root, "error", err.Error(), "review child ownership")
			return false, err
		}
		for _, child := range children {
			if child.Missing {
				report(child.Path, "warning", "missing child", "review plan --recursive")
				missing = true
			}
		}
		if _, err := c.decisionTemplate(o.Files, root, o.Templates); err != nil {
			report(root, "error", err.Error(), "check conventions.decisions.template")
			return false, err
		}
		if len(c.Repos) > 0 && !o.Sources.Available() {
			report(root, "error", "Git unavailable", "install Git for repo sync")
			return false, fmt.Errorf("install Git for repo sync")
		}
	}
	drift, err := probe.execute(root, item)
	if err != nil {
		action := "review config validate and plan"
		switch failureCodeOf(err) {
		case invalidDecision, invalidDecisionLink:
			action = "review decision filenames, IDs and reciprocal links before writing"
		case migrationEndpoint:
			action = "review both migration paths and restore the last consistent snapshot and history"
		case migrationHistory, rollbackBlocked:
			action = "inspect migration list and review rollback before recovery"
		}
		report(root, "error", err.Error(), action)
		return false, err
	}
	for _, value := range probe.out.Items {
		switch v := value.(type) {
		case ResourceFinding:
			report(v.Path, "warning", v.Status, "review plan and local changes")
		case Warning:
			drift = true
			report(v.Path, "warning", v.Status, v.Action)
		case checkout:
			report(v.Path, "warning", v.Status, "inspect repo status")
		default:
			report(root, "warning", "pending layout change", "review migration plan")
		}
	}
	if missing {
		drift = true
	}
	if !drift && len(probe.out.Items) == 0 {
		report(root, "ok", "ready (this root only)", "use check --recursive to verify child spaces")
	}
	return drift, nil
}
