package app

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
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
				return &PathConflict{p}
			}
		}
		for p := range m.Files {
			if blocked(p) {
				return &PathConflict{p}
			}
		}
		for _, version := range m.Migrations {
			for _, op := range version {
				if blocked(op.From) || blocked(op.To) {
					return fail(MigrationEndpoint, "refusing to move host space: %s", child)
				}
			}
		}
	}
	return nil
}

type ChildLocationError struct {
	Path  string
	cause error
}

func (e *ChildLocationError) Error() string { return e.cause.Error() }
func (e *ChildLocationError) Unwrap() error { return e.cause }

type SpaceNode struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Parent     string `json:"parent,omitempty"`
	Missing    bool   `json:"missing,omitempty"`
	item       registration
	configPath string
}

func (n SpaceNode) children(files Files, c *config) ([]SpaceNode, error) {
	var children []SpaceNode
	if c == nil || len(c.Spaces) == 0 {
		return nil, nil
	}
	base := c.Layout["spaces"]
	if _, err := files.Checked(n.Path, base); err != nil {
		return nil, err
	}
	for _, key := range sortedKeys(c.Spaces) {
		child := SpaceNode{Name: key, Parent: n.Path, Path: filepath.Join(n.Path, base, key)}
		info, err := files.Lookup(child.Path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			child.Missing = true
		case err != nil || !info.IsDir():
			return nil, &ChildLocationError{child.Path, fmt.Errorf("unsafe child location: %s", child.Path)}
		default:
			file, err := files.Lookup(filepath.Join(child.Path, "space.json"))
			if err != nil || !file.Mode().IsRegular() {
				return nil, &ChildLocationError{child.Path, fmt.Errorf("occupied child location %s; review and adopt it explicitly", child.Path)}
			}
		}
		children = append(children, child)
	}
	return children, nil
}

// unlisted finds nested declarations that neither the parent nor the caller names.
// It stops at each one, because that space controls everything below it.
func (o execution) unlisted(n SpaceNode, c *config, named []SpaceNode) ([]SpaceNode, error) {
	repos, scratch := "repos", "scratch"
	if c != nil {
		repos, scratch = c.Layout["repos"], c.Layout["scratch"]
	}
	skipped := map[string]bool{}
	for _, dir := range []string{repos, scratch, ".agents"} {
		skipped[resource.PathKey(filepath.Join(n.Path, dir))] = true
	}
	for _, other := range named {
		skipped[resource.PathKey(other.Path)] = true
	}
	var found []SpaceNode
	err := o.Layouts.Walk(n.Path, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == n.Path || !entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(n.Path, path)
		if err != nil {
			return err
		}
		if !resource.SafePath(rel) || skipped[resource.PathKey(path)] {
			return filepath.SkipDir
		}
		// A checkout's declaration belongs to its own repository.
		if _, err := o.Files.Lookup(filepath.Join(path, ".git")); err == nil {
			return filepath.SkipDir
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if _, err := o.Files.Lookup(filepath.Join(path, "space.json")); errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
		found = append(found, SpaceNode{Parent: n.Path, Path: path})
		return filepath.SkipDir
	})
	return found, err
}

func (o execution) forRoot(command, configPath string) execution {
	return execution{Service: o.Service, registry: o.registry, Request: Request{Command: command, Target: Target{ConfigPath: configPath}}, out: &Report{}}
}

func (o execution) tree(roots []SpaceNode) (bool, error) {
	var nodes []SpaceNode
	seen := map[string]bool{}
	var physical []fs.FileInfo
	var visit func(SpaceNode) error
	visit = func(n SpaceNode) error {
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
			if n.Parent != "" && n.Name != "" && m.Config.Name != n.Name {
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
		nested, err := o.unlisted(n, m.Config, slices.Concat(roots, children))
		if err != nil {
			return err
		}
		for _, child := range append(children, nested...) {
			if err := visit(child); err != nil {
				if o.out.Root == "" {
					o.out.Root = child.Path
				}
				return fail(ChildConflict, "%w", err)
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

func (o execution) previewChild(n SpaceNode) error {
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
		change{status: "create", path: path}.report(metadata, o)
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
		children, err := (SpaceNode{Path: root}).children(o.Files, c)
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
		switch FailureCodeOf(err) {
		case InvalidDecision, InvalidDecisionLink:
			action = "review decision filenames, IDs and reciprocal links before writing"
		case MigrationEndpoint:
			action = "review both migration paths and restore the last consistent snapshot and history"
		case MigrationHistory, RollbackBlocked:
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
		case CheckoutFinding:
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
