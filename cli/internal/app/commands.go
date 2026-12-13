package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type Target struct {
	Path, Space, ConfigPath string
	Recursive               bool
}

type Request struct {
	Target
	Command                                       string
	DryRun, Fresh, DirectoriesOnly                bool
	TemplateNames                                 []string
	Argument, Title, With, Branch, Ref, SkillPath string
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
		"meeting filename", "decision create", "decision list", "decision show", "decision supersede",
		"repo add", "repo remove", "repo list", "repo status", "repo sync",
		"skill add", "skill remove", "skill list", "skill sync",
		"config show", "config validate", "config diff":
	default:
		return false, fmt.Errorf("unknown command %q", o.Command)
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
	if err := opt.protectChildren(root, m); err != nil {
		return false, err
	}
	opt.out.Source = m.Source
	if m.Source == "" {
		opt.out.Source = "host registry"
	}
	switch opt.Command {
	case "adopt":
		if opt.DryRun {
			if m.Config != nil {
				opt.data(m.Config)
			} else {
				opt.data(m)
			}
		} else {
			opt.data("Adopted " + root + "; review with spaces plan")
		}
		return false, nil
	case "meeting filename":
		if m.Config == nil {
			return false, errors.New("meeting filenames require version 1")
		}
		name, err := m.Config.meetingFilename(opt.Argument, opt.Title)
		if err != nil {
			return false, err
		}
		opt.data(name)
		return false, nil
	case "config show":
		if m.Config != nil {
			opt.data(m.Config)
		} else {
			opt.data(m)
		}
		return false, nil
	case "config validate":
		if m.Config != nil {
			if err := m.Config.validateSources(root, opt.Service); err != nil {
				return false, err
			}
			prior, err := baseline(opt.Files, root)
			if err != nil {
				return false, err
			}
			if err := m.Config.validateDecisionChange(opt.Files, root, prior); err != nil {
				return false, err
			}
		}
		opt.data("valid")
		return false, nil
	}
	switch opt.Command {
	case "migration create", "migration generate", "init", "sync", "migrate", "rollback", "decision create", "decision supersede", "repo sync", "repo add", "repo remove", "skill add", "skill remove", "skill sync":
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
	if m.Source == "" && (opt.Command == "repo add" || opt.Command == "repo remove" || opt.Command == "skill add" || opt.Command == "skill remove") {
		section := strings.Fields(opt.Command)[0] + "s"
		for _, key := range sortedKeys(opt.registry) {
			if opt.registry[key].Root == item.Root {
				return false, fmt.Errorf("read-only host source; edit %s.declaration.%s in the host configuration", key, section)
			}
		}
		return false, fmt.Errorf("edit %s in the host declaration for %s", section, root)
	}
	if strings.HasPrefix(opt.Command, "repo ") {
		if m.Config == nil {
			return false, errors.New("repo commands require version 1")
		}
		if opt.Command == "repo add" || opt.Command == "repo remove" {
			return false, opt.repoEdit(root, m)
		}
		if opt.Command == "repo list" {
			opt.listRepositories(m.Config)
			return false, nil
		}
		if opt.Command == "repo status" {
			_, err := opt.previewRepositories(root, m.Config)
			return false, err
		}
	}
	if strings.HasPrefix(opt.Command, "skill ") && m.Config == nil {
		return false, errors.New("skill commands require version 1")
	}
	if opt.Command == "skill add" || opt.Command == "skill remove" {
		return false, opt.skillEdit(root, m)
	}
	if m.Config != nil {
		if err := m.loadTransitions(opt.Files, root); err != nil {
			return false, fail(MigrationHistory, "%w", err)
		}
		if err := opt.protectChildren(root, m); err != nil {
			return false, err
		}
		if opt.Command == "sync" || opt.preflight {
			if _, err := m.Config.decisionTemplate(opt.Files, root, opt.Templates); err != nil {
				return false, err
			}
		}
		m.Fresh = opt.Fresh
	}
	if opt.Command == "migration list" || opt.Command == "migration show" {
		s, err := opt.loadState(root)
		if err != nil {
			return false, err
		}
		return false, opt.history(root, m, s)
	}
	if m.draft() {
		return false, fail(MigrationHistory, "unfinished migration draft; review operations, set draft=false and update the snapshot before applying")
	}
	if opt.Command == "migration create" || opt.Command == "migration generate" {
		if m.Config == nil {
			return false, errors.New("generation requires version 1")
		}
		s, err := opt.loadState(root)
		if err != nil {
			return false, err
		}
		if err := s.verifyHistory(m); err != nil {
			return false, err
		}
		return false, opt.generate(root, m, s)
	}
	if m.Config != nil {
		moves, err := opt.compare(root, m.Config)
		if err != nil || opt.Command == "config diff" {
			return false, err
		}
		if moves {
			if opt.preflight {
				return false, errors.New("unreviewed relocation")
			}
			switch opt.Command {
			case "sync", "migrate", "repo sync", "decision create", "decision supersede":
				return false, errors.New("layout changed; generate and review a migration first")
			case "check", "doctor":
				return true, nil
			case "plan":
				opt.Command = "migration plan"
				return opt.apply(root, m)
			}
		}
	} else if opt.Command == "config diff" {
		return false, errors.New("config diff requires version 1")
	}
	if m.Config != nil && (opt.Command == "check" || opt.Command == "doctor") {
		if info, e := opt.Files.Checked(root, m.Config.Layout["decisions"]); e == nil && info != nil && !info.IsDir() {
			opt.emit(ResourceFinding{Path: m.Config.Layout["decisions"], Status: "conflict"})
			return true, nil
		}
		if _, err := opt.loadState(root); err != nil {
			return false, err
		}
		records, err := m.Config.decisions(opt.Files, root)
		if err != nil {
			return false, err
		}
		if err := verifyDecisionLinks(records); err != nil {
			return false, err
		}
	}
	if strings.HasPrefix(opt.Command, "decision ") {
		if m.Config == nil {
			return false, errors.New("decisions require version 1")
		}
		var journal *state
		if opt.Command == "decision create" || opt.Command == "decision supersede" {
			s, e := opt.loadJournal(root)
			if e != nil {
				return false, e
			}
			if s.PendingLink != nil && opt.Command != "decision supersede" {
				return false, s.PendingLink.interrupted()
			}
			journal = s
			pending, e := s.pendingVersions(opt.Layouts, root, m)
			if e != nil {
				return false, e
			}
			if len(pending) > 0 {
				return false, errors.New("pending migration")
			}
		}
		return false, opt.decision(root, m.Config, journal)
	}
	return opt.apply(root, m)
}

func (opt execution) apply(root string, m manifest) (bool, error) {
	state, err := opt.loadState(root)
	if err != nil {
		return false, err
	}
	skillsOnly := opt.Command == "skill sync"
	if m.Config != nil && opt.Command != "rollback" && opt.Command != "migrate" && opt.Command != "repo sync" && opt.Command != "migration plan" {
		if err := opt.prepareSkills(root, &m, state); err != nil {
			return false, err
		}
		if opt.Command == "skill list" {
			return false, nil
		}
		if opt.Command == "skill sync" {
			m.Directories = nil
			opt.Command = "sync"
		}
	}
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
	if (opt.Command == "migration plan" || opt.Command == "plan" && !opt.preflight) && len(pending) > 0 && m.Config != nil {
		if err := opt.references(root, m.Config, pending); err != nil {
			return false, err
		}
	}
	if opt.Command == "migration plan" {
		return false, nil
	}
	if len(pending) > 0 && (opt.preflight || opt.Command == "sync" || opt.Command == "repo sync") {
		return false, errors.New("pending moves require explicit migration")
	}
	if opt.Command == "repo sync" {
		return false, opt.syncRepositories(root, m.Config)
	}
	repoDrift := false
	includeRepos := m.Config != nil && !skillsOnly && opt.Command != "migrate"
	changes, err := inspectTree(opt.Files, root, m, state)
	changes = append(changes, m.PendingSkills...)
	if err != nil {
		return false, err
	}
	if opt.preflight || opt.Command == "migrate" || opt.Command == "sync" || opt.Command == "init" {
		for _, change := range changes {
			if change.status == "conflict" {
				return false, &PathConflict{Path: change.path}
			}
		}
		if opt.preflight {
			return false, opt.preflightRepositories(root, m.Config)
		}
		if opt.Command == "migrate" {
			completed, err := state.migrate(opt.Layouts, root, pending)
			if err != nil {
				opt.out.Changed = len(completed) > 0
				opt.out.Data = map[string][]string{"completed": completed}
				return false, fail(MigrationHistory, "review migration history before retrying: %w", err)
			}
			if len(completed) > 0 && m.Config != nil {
				opt.emit(ReviewReferences{})
			}
			return false, nil
		}
		if includeRepos {
			if err := opt.syncRepositories(root, m.Config); err != nil {
				return false, err
			}
		}
		completed, err := synchronize(opt.Files, root, m, state, changes, opt.DirectoriesOnly)
		if err != nil {
			for _, c := range completed {
				c.report(root, m, opt)
			}
			return false, err
		}
	}
	for _, change := range changes {
		if opt.Command == "plan" && change.status == "missing" && moveDestination(pending, change.path) {
			continue
		}
		change.report(root, m, opt)
	}
	if includeRepos && opt.Command != "sync" && opt.Command != "init" {
		repoDrift, err = opt.previewRepositories(root, m.Config)
		if err != nil {
			return false, err
		}
	}
	if (opt.Command == "check" || opt.Command == "doctor") && (repoDrift || len(changes) > 0 || len(pending) > 0) {
		return true, nil
	}
	return false, nil
}
