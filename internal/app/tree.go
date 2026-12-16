package app

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

// Host declarations have no spaces.json marker for filesystem checks to find.
func (o execution) protectChildren(root string, m manifest) error {
	for _, version := range m.Migrations {
		for _, op := range version {
			for _, exclude := range m.Config.Exclude {
				if overlaps(op.From, exclude) || overlaps(op.To, exclude) {
					return fail(MigrationEndpoint, "move overlaps excluded path: %s", exclude)
				}
			}
		}
	}
	for _, entry := range o.registry {
		if !entry.hostDefined() {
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
		for key, typ := range m.Config.Types {
			for name, t := range typ.Templates {
				if conflict(t.Source) {
					return fmt.Errorf("types.%s.templates.%s: protected host space: %s", key, name, t.Source)
				}
			}
		}
		if blocked(".spaces") {
			return fmt.Errorf("protected host space: %s", child)
		}
		for _, p := range m.Directories {
			if conflict(p) {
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

func overlaps(a, b string) bool {
	a, b = resource.PathKey(a), resource.PathKey(b)
	return containsPath(a, b) || containsPath(b, a)
}

type SpaceNode struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Parent     string `json:"parent,omitempty"`
	item       registration
	configPath string
}

type spaceEntry struct {
	path, rel, key, reason string
	dir                    bool
}

// A parent must not read even the declaration inside an unmanaged folder.
func (o execution) walkSpace(root string, c *config, child func(string), visit func(spaceEntry) error) error {
	if !c.Types[c.Root].managed() {
		return nil
	}
	parents := map[string]string{".": c.Root}
	skipped := map[string]bool{}
	for _, item := range o.registry {
		if item.hostDefined() {
			path, err := o.Locations.Canonical(item.Root)
			if err != nil {
				return err
			}
			skipped[resource.PathKey(path)] = true
		}
	}
	return o.Layouts.Walk(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if c.excluded(rel) || skipped[resource.PathKey(path)] || strings.EqualFold(entry.Name(), ".git") || strings.EqualFold(entry.Name(), ".spaces") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if rel == resource.Declaration || !entry.IsDir() && !entry.Type().IsRegular() {
			return nil
		}
		key, reason := c.classify(parents[filepath.Dir(rel)], entry.Name(), entry.IsDir())
		opaque := entry.IsDir() && key != "" && !c.Types[key].managed()
		if entry.IsDir() && !opaque {
			if _, err := o.Files.Lookup(filepath.Join(path, resource.Declaration)); err == nil {
				if child != nil {
					child(path)
				}
				return filepath.SkipDir
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			parents[rel] = key
		}
		if visit != nil {
			if err := visit(spaceEntry{path, rel, key, reason, entry.IsDir()}); err != nil {
				return err
			}
		}
		if opaque || entry.IsDir() && key == "" && child == nil && o.Command != "migration plan" && o.Command != "plan" {
			return filepath.SkipDir
		}
		return nil
	})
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
		m, err := loadManifest(n.Path, n.item, o.forRoot("inspect", n.configPath))
		if err != nil {
			return err
		}
		n.Name = m.Config.Name
		nodes = append(nodes, n)
		var children []SpaceNode
		err = o.walkSpace(n.Path, m.Config, func(path string) {
			for _, root := range roots {
				if resource.PathKey(path) == resource.PathKey(root.Path) {
					return
				}
			}
			children = append(children, SpaceNode{Parent: n.Path, Path: path})
		}, nil)
		if err != nil {
			return err
		}
		for _, child := range children {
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

func (o execution) doctor(root string, item registration) (bool, error) {
	report := func(path, severity, reason, action string) {
		o.emit(Diagnostic{path, severity, reason, action})
	}
	probe := o.forRoot("doctor", o.ConfigPath)
	drift, err := probe.execute(root, item)
	if err != nil {
		action := "review config validate and plan"
		switch FailureCodeOf(err) {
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
		case FileFinding:
			report(v.Path, "warning", v.Message(), "review the folder and content type")
		case ResourceFinding:
			report(v.Path, "warning", v.Status, "review plan and local changes")
		case Warning:
			drift = true
			report(v.Path, "warning", v.Status, v.Action)
		default:
			report(root, "warning", "pending layout change", "review migration plan")
		}
	}
	if !drift && len(probe.out.Items) == 0 {
		report(root, "ok", "ready (this root only)", "use check --recursive to verify child spaces")
	}
	return drift, nil
}
