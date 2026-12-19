package app

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

func (m manifest) checkMoveExclusions() error {
	for _, version := range m.Migrations {
		for _, op := range version {
			for _, exclude := range m.Config.Exclude {
				if overlaps(op.From, exclude) || overlaps(op.To, exclude) {
					return fail(MigrationEndpoint, "move overlaps excluded path: %s", exclude)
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
	Name   string `json:"name"`
	Path   string `json:"path"`
	Parent string `json:"parent,omitempty"`
}

type spaceEntry struct {
	path, rel, key, reason string
	dir                    bool
}

// A folded name alone cannot distinguish aliases from separate folders on
// a case-sensitive filesystem.
func (o execution) folderName(parent *contentType, path string, entry fs.DirEntry) (string, error) {
	name := entry.Name()
	if parent == nil || len(parent.children) == 0 || parent.children[name] != "" {
		return name, nil
	}
	required := parent.requiredNames[resource.PathKey(name)]
	if required == "" {
		return name, nil
	}
	info, err := o.Files.Lookup(filepath.Join(filepath.Dir(path), required))
	if errors.Is(err, fs.ErrNotExist) {
		return name, nil
	}
	if err != nil {
		return "", err
	}
	actual, err := entry.Info()
	if err != nil {
		return "", err
	}
	if o.Locations.SameFile(info, actual) {
		return required, nil
	}
	return name, nil
}

// A parent must not read even the declaration inside an unmanaged folder.
func (o execution) walkSpace(root string, c *config, child func(string), visit func(spaceEntry) error) error {
	if !c.Types[c.Root].managed() {
		return nil
	}
	type folder struct{ rel, key string }
	parents := map[string]folder{root: {".", c.Root}}
	return o.Layouts.Walk(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		parent := parents[filepath.Dir(path)]
		name := entry.Name()
		rel := filepath.Join(parent.rel, name)
		if c.excluded(rel) || strings.EqualFold(entry.Name(), ".git") || strings.EqualFold(entry.Name(), ".spaces") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if o.Definition != "" && entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("linked entry in managed layout: %s", rel)
		}
		if rel == resource.Declaration || !entry.IsDir() && !entry.Type().IsRegular() {
			return nil
		}
		if entry.IsDir() {
			name, err = o.folderName(c.Types[parent.key], path, entry)
			if err != nil {
				return err
			}
			rel = filepath.Join(parent.rel, name)
		}
		key, reason := c.classify(parent.key, name, entry.IsDir())
		opaque := entry.IsDir() && key != "" && !c.Types[key].managed()
		if entry.IsDir() && (!opaque || o.Definition != "") {
			if _, err := o.Files.Lookup(filepath.Join(path, resource.Declaration)); err == nil {
				if o.Definition != "" {
					return fmt.Errorf("nested space in managed layout: %s", rel)
				}
				if child != nil {
					child(path)
				}
				return filepath.SkipDir
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			parents[path] = folder{rel, key}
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

func (o execution) forRoot(command string) execution {
	return execution{Service: o.Service, Request: Request{Command: command}, out: &Report{}}
}

func (o execution) tree(root string) (bool, error) {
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
		m, err := loadManifest(n.Path, o.forRoot("inspect"))
		if err != nil {
			return err
		}
		n.Name = m.Config.Name
		nodes = append(nodes, n)
		var children []SpaceNode
		err = o.walkSpace(n.Path, m.Config, func(path string) {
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
	if err := visit(SpaceNode{Path: root}); err != nil {
		o.out.Phase = "discovery"
		if o.out.Root == "" {
			o.out.Root = root
		}
		return false, err
	}
	if o.Command == "list" {
		for _, n := range nodes {
			o.emit(n)
		}
		return false, nil
	}
	if o.Command == "sync" {
		for _, n := range nodes {
			probe := o.forRoot("plan")
			probe.preflight = true
			if _, err := probe.execute(n.Path); err != nil {
				o.out.Root = n.Path
				o.out.Phase = "preflight"
				return false, fmt.Errorf("preflight %s: %w", n.Path, err)
			}
		}
	}
	drift := false
	for i, n := range nodes {
		step := o.forRoot(o.Command)
		step.out.Root = n.Path
		o.emit(step.out)
		stepDrift, err := step.execute(n.Path)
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

func (o execution) doctor(root string) (bool, error) {
	report := func(path, severity, reason, action string) {
		o.emit(Diagnostic{path, severity, reason, action})
	}
	probe := o.forRoot("doctor")
	drift, err := probe.execute(root)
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
		case PermissionFinding:
			v.Action = "review folder permissions and access controls"
			o.emit(v)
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
