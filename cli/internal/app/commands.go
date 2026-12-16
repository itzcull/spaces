package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/itzcull/spaces/internal/resource"
)

type Target struct {
	Path, Space, ConfigPath string
	Recursive               bool
}

type Request struct {
	Target
	Command                        string
	DryRun, Fresh, DirectoriesOnly bool
	Argument                       string
	Title, Template, Folder        string
	Moves                          []string
}

func (svc Service) Plan(target Target) Report {
	return svc.Run(Request{Command: "plan", Target: target})
}

func (svc Service) Check(target Target) Report {
	return svc.Run(Request{Command: "check", Target: target})
}

func (svc Service) Sync(target Target) Report {
	return svc.Run(Request{Command: "sync", Target: target})
}

type execution struct {
	Service
	Request
	registry  map[string]registration
	preflight bool
	out       *Report
}

func (o execution) emit(item any)  { o.out.Items = append(o.out.Items, item) }
func (o execution) data(value any) { o.out.Data = value }

func (svc Service) Run(request Request) Report {
	var report Report
	flow := execution{Service: svc, Request: request, out: &report}
	report.Drift, report.Err = flow.run()
	return report
}

func (o execution) run() (bool, error) {
	switch o.Command {
	case "list", "inspect", "check", "plan", "init", "adopt", "sync", "doctor",
		"migration create", "migration generate", "migration list", "migration show", "migration plan", "migrate", "rollback",
		"config show", "config validate", "config diff", "content create":
	default:
		return false, fmt.Errorf("unknown command %q", o.Command)
	}
	if len(o.Moves) > 0 && o.Command != "migration generate" {
		return false, errors.New("move requires migration generate")
	}
	if o.DryRun && o.Command != "adopt" {
		return false, errors.New("dry run requires adopt")
	}
	if (o.Fresh || o.DirectoriesOnly) && o.Command != "sync" {
		return false, errors.New("fresh and directories-only require sync")
	}
	if o.Recursive && (o.DirectoriesOnly || o.Fresh) || o.Fresh && o.DirectoriesOnly {
		return false, errors.New("use --recursive, --fresh or --directories-only separately")
	}
	if o.Recursive && o.Command != "list" && o.Command != "sync" && o.Command != "check" && o.Command != "plan" {
		return false, errors.New("unsupported recursive operation")
	}
	target, space := o.Path, o.Space
	creating := o.Command == "init" || o.Command == "adopt"
	if space != "" && (target != "" || o.ConfigPath != "") || o.ConfigPath != "" && creating != (target != "") {
		return false, fail(InvalidSelector, "conflicting selectors or extra arguments")
	}
	if target == "" {
		target = "."
	}
	if o.ConfigPath != "" && o.Path == "" {
		if filepath.Base(o.ConfigPath) != resource.Declaration {
			return false, fail(InvalidSelector, "select a %s file", resource.Declaration)
		}
		// A configuration directory is a path, even if its basename is registered.
		path, err := o.Locations.Absolute(o.ConfigPath)
		if err != nil {
			return false, err
		}
		o.ConfigPath = path
		target = filepath.Dir(path)
	}
	if space != "" {
		target = space
	}
	registry := map[string]registration{}
	path, data, err := o.Locations.Registry()
	if err != nil {
		return false, err
	}
	if path != "" {
		if json.Unmarshal(data, &registry) != nil || registry == nil {
			return false, fmt.Errorf("invalid registry: %s", path)
		}
	}
	o.registry = registry
	if space != "" && registry[space].Root == "" {
		return false, fail(InvalidSelector, "unknown space %s", space)
	}
	if o.Command == "list" && o.Recursive && o.Path == "" && space == "" && o.ConfigPath == "" && len(registry) > 0 {
		var roots []SpaceNode
		for _, name := range sortedKeys(registry) {
			root, item, err := o.resolveTarget(registry, name)
			if err != nil {
				return false, err
			}
			roots = append(roots, SpaceNode{Name: name, Path: root, item: item})
		}
		return o.tree(roots)
	}
	if o.Command == "list" && !o.Recursive {
		if space != "" || o.ConfigPath != "" || o.Path != "" {
			return false, fail(InvalidSelector, "list requires --recursive to select a root")
		}
		for _, name := range sortedKeys(registry) {
			p := registry[name].Root
			o.emit(RegisteredSpace{Name: name, Path: p})
		}
		return false, nil
	}
	root, item, err := o.resolveTarget(registry, target)
	if err != nil {
		return false, err
	}
	if o.Recursive {
		return o.tree([]SpaceNode{{Path: root, item: item, configPath: o.ConfigPath}})
	}
	if o.Command == "doctor" {
		return o.doctor(root, item)
	}
	return o.execute(root, item)
}

func (opt execution) execute(root string, item registration) (drift bool, resultErr error) {
	opt.out.Root = root
	m, err := loadManifest(root, item, opt)
	if err != nil {
		return false, err
	}
	opt.out.Source = m.Source
	if m.Source == "" {
		opt.out.Source = "host registry"
	}
	switch opt.Command {
	case "adopt":
		if opt.DryRun {
			opt.data(m.Config)
		} else {
			opt.data("Adopted " + root + "; review with spaces plan")
		}
		return false, nil
	case "config show":
		opt.data(m.Config)
		return false, nil
	case "config validate":
		if err := opt.protectChildren(root, m); err != nil {
			return false, err
		}
		for _, dir := range m.Directories {
			if _, err := m.checkedFolder(opt.Files, root, dir); err != nil {
				return false, err
			}
		}
		if err := opt.validateTemplates(root, m.Config); err != nil {
			return false, err
		}
		opt.data("valid")
		return false, nil
	}
	switch opt.Command {
	case "content create", "migration create", "migration generate", "init", "sync", "migrate", "rollback":
		unlock, err := opt.Locks.Lock(root)
		if unlock != nil {
			defer func() {
				if err := unlock(); err != nil {
					resultErr = errors.Join(resultErr, fmt.Errorf("close lock for %s: %w", root, err))
				}
			}()
		}
		if errors.Is(err, ErrBusy) {
			return false, fail(LockBusy, "space is busy: %s; retry after the current operation finishes", root)
		}
		if err != nil {
			return false, err
		}
	}
	switch opt.Command {
	case "plan", "check", "doctor", "inspect", "sync", "content create",
		"config diff", "migration generate", "migration create", "migrate":
		if err := opt.inspectContents(root, &m); err != nil {
			return false, err
		}
	}
	if err := m.loadTransitions(opt.Files, root); err != nil {
		return false, fail(MigrationHistory, "%w", err)
	}
	if err := opt.protectChildren(root, m); err != nil {
		return false, err
	}
	m.Fresh = opt.Fresh
	s, err := opt.loadState(root)
	if err != nil {
		return false, err
	}
	if opt.Command == "migration list" || opt.Command == "migration show" {
		return false, opt.history(root, m, s)
	}
	if m.draft() {
		return false, fail(MigrationHistory, "unfinished migration draft; review operations, set draft=false and update the snapshot before applying")
	}
	if opt.Command == "migration create" || opt.Command == "migration generate" {
		if err := s.verifyHistory(m); err != nil {
			return false, err
		}
		return false, opt.generate(root, m, s)
	}
	moves, err := opt.compare(root, m, s)
	if err != nil || opt.Command == "config diff" {
		return false, err
	}
	if moves {
		if opt.preflight {
			return false, errors.New("unreviewed relocation")
		}
		switch opt.Command {
		case "sync", "migrate", "content create":
			return false, errors.New("layout changed; review config diff and use migration generate NAME --move FROM=TO")
		case "check", "doctor":
			return true, nil
		case "plan":
			opt.Command = "migration plan"
			return opt.apply(root, m, s)
		}
	}
	return opt.apply(root, m, s)
}

func (opt execution) apply(root string, m manifest, state *state) (bool, error) {
	if opt.Command == "rollback" {
		outcome, err := state.rollback(opt.Layouts, root, m)
		if outcome.Version != 0 {
			opt.out.Data = outcome
			opt.out.Changed = len(outcome.Restored) > 0
		}
		return false, err
	}
	pending, err := state.pendingVersions(opt.Layouts, root, m)
	if err != nil {
		return false, err
	}
	if opt.Command == "content create" {
		if len(pending) > 0 {
			return false, errors.New("pending moves require explicit migration")
		}
		return false, opt.createContent(root, m)
	}
	if opt.Command == "doctor" && len(state.History) > 0 {
		last := state.History[len(state.History)-1]
		if len(last.Before) > 0 {
			if _, err := last.reverseMoves(opt.Layouts, root); err != nil {
				opt.emit(Warning{root, "rollback blocked: " + err.Error(), "preserve later edits and review migration list"})
			}
		}
	}
	for i, moves := range pending {
		for _, move := range moves {
			line := fmt.Sprintf("move v%d %s -> %s", len(state.History)+i+1, move.From, move.To)
			if opt.Command == "doctor" {
				opt.emit(Warning{move.From, line, "review migration plan"})
			} else {
				opt.emit(PlannedMove{len(state.History) + i + 1, move.From, move.To, move.Definition})
			}
		}
	}
	if (opt.Command == "migration plan" || opt.Command == "plan" && !opt.preflight) && len(pending) > 0 {
		if err := opt.references(root, m.Config, pending); err != nil {
			return false, err
		}
	}
	if opt.Command == "migration plan" {
		return false, nil
	}
	if len(pending) > 0 && (opt.preflight || opt.Command == "sync") {
		return false, errors.New("pending moves require explicit migration")
	}
	changes := m.inspectTree(opt.Files, root)
	if opt.preflight || opt.Command == "migrate" || opt.Command == "sync" || opt.Command == "init" {
		for _, change := range changes {
			if change.Status == "conflict" {
				return false, &PathConflict{Path: change.Path}
			}
		}
		if opt.preflight {
			return false, nil
		}
		if opt.Command == "migrate" {
			completed, err := state.migrate(opt.Layouts, root, pending)
			if err != nil {
				opt.out.Changed = len(completed) > 0
				opt.out.Data = map[string][]string{"completed": completed}
				return false, fail(MigrationHistory, "review migration history before retrying: %w", err)
			}
			if len(completed) > 0 {
				opt.emit(ReviewReferences{})
			}
			return false, nil
		}
		if err := opt.synchronize(root, m, changes); err != nil {
			return false, err
		}
		if opt.Command == "sync" && !opt.DirectoriesOnly {
			state.Synced = m.Config
			return false, state.save()
		}
		return false, nil
	}
	for _, change := range changes {
		if opt.Command == "plan" && change.Status == "missing" {
			if moveDestination(pending, change.Path) {
				continue
			}
			change.Status = "mkdir"
		}
		opt.emit(change)
	}
	if opt.Command == "check" || opt.Command == "doctor" {
		for _, issue := range m.findings {
			opt.emit(issue)
		}
		return len(m.findings) > 0 || len(changes) > 0 || len(pending) > 0, nil
	}
	return false, nil
}
