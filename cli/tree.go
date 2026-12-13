package main

import (
	"errors"
	"fmt"
	"github.com/itzcull/spaces/internal/resource"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
)

// Host declarations have no space.json marker for filesystem checks to find.
func (o options) protectChildren(root string, m manifest) error {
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

func (o options) tree(roots []node) (int, error) {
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
		m, err := loadManifest(n.Path, n.item, options{Service: o.Service, command: "inspect", configPath: n.configPath})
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
			return 0, err
		}
	}
	if o.command == "list" {
		for _, n := range nodes {
			line := n.Name + " " + n.Path
			if n.Missing {
				line += " missing"
			}
			o.emit(n, line)
		}
		return 0, nil
	}
	if o.command == "sync" {
		for _, n := range nodes {
			if n.Missing {
				continue
			}
			probe := options{Service: o.Service, registry: o.registry, command: "plan", configPath: n.configPath, json: true, preflight: true, out: &result{}}
			if _, err := probe.execute(n.Path, n.item); err != nil {
				o.out.Root = n.Path
				o.out.Phase = "preflight"
				return 0, fmt.Errorf("preflight %s: %w", n.Path, err)
			}
		}
	}
	code := 0
	for i, n := range nodes {
		step := o
		step.configPath = n.configPath
		step.out = &result{Root: n.Path, Items: []any{}}
		if !o.json {
			fmt.Println(n.Path)
		}
		if n.Missing && o.command == "check" {
			step.out.finish(1, nil)
			step.out.Items = append(step.out.Items, n)
			o.emit(step.out, "missing child "+n.Path)
			code = 1
			continue
		}
		if n.Missing && o.command == "plan" {
			step.out.finish(0, nil)
			if err := step.previewChild(n); err != nil {
				return 0, err
			}
			if o.json {
				o.out.Items = append(o.out.Items, step.out)
			}
			continue
		}
		if n.Missing {
			step.command = "init"
		}
		resultCode, err := step.execute(n.Path, n.item)
		step.out.finish(resultCode, err)
		o.out.changed = o.out.changed || step.out.changed
		if err != nil {
			o.out.Root = n.Path
			o.out.Phase = "execution"
			o.emit(step.out, "failed "+n.Path)
			for _, next := range nodes[i+1:] {
				o.out.NotProcessed = append(o.out.NotProcessed, next.Path)
			}
			if len(o.out.NotProcessed) == 0 {
				return 0, fmt.Errorf("%s: %w", n.Path, err)
			}
			return 0, fmt.Errorf("%s: %w; not processed: %s", n.Path, err, strings.Join(o.out.NotProcessed, ", "))
		}
		if o.json {
			o.out.Items = append(o.out.Items, step.out)
		}
		code = max(code, resultCode)
	}
	return code, nil
}

func (o options) previewChild(n node) error {
	data, err := o.initialDeclaration(n.Path)
	if err != nil {
		return err
	}
	m, err := o.Templates.Resolve(data)
	if err != nil {
		return err
	}
	o.emit(n, "missing child "+n.Path)
	// Init writes the declaration and snapshot before syncing the managed resources.
	metadata := manifest{Files: map[string]string{"space.json": string(data), snapshotPath: string(pretty(m.Config))}}
	for _, path := range []string{"space.json", snapshotPath} {
		change{status: "create", path: path}.report(n.Path, metadata, o)
	}
	_, err = o.apply(n.Path, m)
	return err
}

func gitAvailable() bool { _, err := exec.LookPath("git"); return err == nil }

func (o options) doctor(root string, item registration) (int, error) {
	report := func(path, severity, reason, action string) {
		o.emit(map[string]string{"path": path, "severity": severity, "reason": reason, "action": action}, severity+" "+path+": "+reason+"; "+action)
	}
	missing := false
	probe := options{Service: o.Service, registry: o.registry, command: "doctor", configPath: o.configPath, json: true, out: &result{}}
	m, err := loadManifest(root, item, probe)
	if err != nil {
		report(root, "error", err.Error(), "review the declaration")
		return 0, err
	}
	if c := m.Config; c != nil {
		children, err := (node{Path: root}).children(o.Files, c)
		if err != nil {
			report(root, "error", err.Error(), "review child ownership")
			return 0, err
		}
		for _, child := range children {
			if child.Missing {
				report(child.Path, "warning", "missing child", "review plan --recursive")
				missing = true
			}
		}
		if _, err := c.decisionTemplate(root, o.Templates); err != nil {
			report(root, "error", err.Error(), "check conventions.decisions.template")
			return 0, err
		}
		if len(c.Repos) > 0 && !gitAvailable() {
			report(root, "error", "Git unavailable", "install Git for repo sync")
			return 0, fmt.Errorf("install Git for repo sync")
		}
	}
	code, err := probe.execute(root, item)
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
		return 0, err
	}
	for _, value := range probe.out.Items {
		switch v := value.(type) {
		case map[string]string:
			action := v["action"]
			if action == "" {
				action = "review plan and local changes"
			} else {
				code = 1
			}
			report(v["path"], "warning", v["status"], action)
		case checkout:
			report(v.Path, "warning", v.Status, "inspect repo status")
		default:
			report(root, "warning", "pending layout change", "review migration plan")
		}
	}
	if missing {
		code = 1
	}
	if code == 0 && len(probe.out.Items) == 0 {
		report(root, "ok", "ready (this root only)", "use check --recursive to verify child spaces")
	}
	return code, nil
}
