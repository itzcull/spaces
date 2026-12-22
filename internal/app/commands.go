package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/resource"
)

type Target struct {
	Path, ConfigPath string
	Recursive        bool
}

type Request struct {
	Target
	Command                           string
	DryRun, Fresh                     bool
	Argument, From, Definition, Alias string
	Title, Template, Folder           string
	Moves                             []string
	Program                           []string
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
	if o.Definition != "" && (o.Command != "check" || o.ConfigPath != "" || o.Recursive) {
		return false, SelectorError("use --definition only with check, without --config or --recursive")
	}
	if o.From != "" && (o.ConfigPath != "" || (o.Command != "init" && o.Command != "adopt")) {
		return false, SelectorError("use --from only with init or adopt, without --config")
	}
	switch o.Command {
	case "registry list", "registry show":
		item, err := o.registryItem(o.Argument, strings.TrimPrefix(o.Command, "registry "))
		if err == nil {
			o.out.Source = item.source
			o.data(item.data)
		}
		return false, err
	case "add", "get", "doctor --env", "env", "exec", "open", "trust", "untrust", "hooks install", "hooks uninstall", "list", "current", "root", "inspect", "check", "plan", "init", "adopt", "sync", "doctor",
		"migration create", "migration generate", "migration list", "migration show", "migration plan", "migrate", "rollback",
		"config show", "config validate", "config diff", "content create":
	default:
		return false, fmt.Errorf("unknown command %q", o.Command)
	}
	if o.Command == "exec" && (len(o.Program) == 0 || o.Program[0] == "") {
		return false, errors.New("expected exec [TARGET] -- PROGRAM [ARG...]")
	}
	if len(o.Moves) > 0 && o.Command != "migration generate" {
		return false, errors.New("move requires migration generate")
	}
	if o.DryRun && o.Command != "adopt" {
		return false, errors.New("dry run requires adopt")
	}
	if o.Fresh && o.Command != "sync" {
		return false, errors.New("fresh requires sync")
	}
	if o.Recursive && o.Fresh {
		return false, errors.New("use --recursive or --fresh separately")
	}
	if o.Recursive && o.Command != "list" && o.Command != "sync" && o.Command != "check" && o.Command != "plan" {
		return false, errors.New("unsupported recursive operation")
	}
	switch o.Command {
	case "get", "doctor --env", "env", "exec", "open", "trust", "untrust":
		if o.ConfigPath != "" {
			return false, SelectorError("--config does not apply to %s", o.Command)
		}
		if o.Command == "get" {
			return o.getProperty()
		}
		if o.Command == "trust" || o.Command == "untrust" {
			return false, o.manageTrust()
		}
		return o.runTrusted()
	}
	target := o.Path
	creating := o.Command == "init" || o.Command == "adopt"
	if o.ConfigPath != "" && creating != (target != "") {
		return false, fail(InvalidSelector, "conflicting selectors or extra arguments")
	}
	if target == "" {
		target = "."
	}
	if o.ConfigPath != "" && o.Path == "" {
		if filepath.Base(o.ConfigPath) != resource.Declaration {
			return false, fail(InvalidSelector, "select a %s file", resource.Declaration)
		}
		target, _ = filepath.Split(o.ConfigPath)
		if target == "" {
			target = "."
		}
	}
	root, err := o.resolveTarget(target)
	if err != nil {
		return false, err
	}
	if (o.Command == "current" || o.Command == "root") && o.ConfigPath == "" {
		root, err = o.enclosingRoot(root)
		if err != nil {
			return false, err
		}
	}
	if o.Definition != "" {
		return o.checkDefinition(root)
	}
	if o.Recursive {
		return o.tree(root)
	}
	if o.Command == "hooks install" || o.Command == "hooks uninstall" {
		return false, o.manageHook(root)
	}
	if o.Command == "doctor" {
		return o.doctor(root)
	}
	return o.execute(root)
}

func (o execution) manageHook(root string) error {
	o.out.Root = root
	if o.Command == "hooks install" {
		m, err := loadManifest(root, o)
		if err != nil {
			return err
		}
		o.out.Source = m.Source
		o.out.Changed, err = o.Hooks.InstallPreCommit(root)
		if err != nil {
			return err
		}
		if o.out.Changed {
			o.data("Installed Spaces pre-commit hook")
		} else {
			o.data("Spaces pre-commit hook already installed")
		}
		return nil
	}
	changed, err := o.Hooks.UninstallPreCommit(root)
	if err != nil {
		return err
	}
	o.out.Changed = changed
	if changed {
		o.data("Removed Spaces pre-commit hook")
	} else {
		o.data("No Spaces pre-commit hook installed")
	}
	return nil
}

func (opt execution) execute(root string) (drift bool, resultErr error) {
	opt.out.Root = root
	m, err := loadManifest(root, opt)
	if err != nil {
		return false, err
	}
	opt.out.Source = m.Source
	switch opt.Command {
	case "current":
		opt.data(m.Config.Name)
		return false, nil
	case "root":
		opt.data(root)
		return false, nil
	case "list":
		opt.emit(SpaceNode{Name: m.Config.Name, Path: root})
		return false, nil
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
	case "add", "content create", "migration create", "migration generate", "init", "sync", "migrate", "rollback":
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
	if opt.Command == "add" {
		return false, opt.addType(root, m)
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
	if err := m.checkMoveExclusions(); err != nil {
		return false, err
	}
	m.Fresh = opt.Fresh
	s, err := opt.loadState(root)
	if err != nil {
		return false, err
	}
	if opt.Fresh && s.journal.Data != nil {
		return false, fail(MigrationEndpoint, "cannot use --fresh with an existing journal; review migration list and restore missing paths")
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
	for _, issue := range m.permissions {
		opt.emit(issue)
	}
	if moves {
		if opt.preflight {
			return false, errors.New("unreviewed relocation")
		}
		switch opt.Command {
		case "sync", "migrate", "content create":
			return false, errors.New("layout changed; review config diff and use migration generate NAME --move FROM=TO")
		case "check", "doctor":
			// An ambiguous baseline must not hide files that break the current rules.
			for _, change := range m.inspectTree(opt.Files, root) {
				opt.emit(change)
			}
			for _, issue := range m.findings {
				opt.emit(issue)
			}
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
			opt.out.Changed = len(completed) > 0
			if err != nil {
				opt.out.Data = map[string][]string{"completed": completed}
				return false, fail(MigrationHistory, "review migration history before retrying: %w", err)
			}
			if opt.out.Changed {
				opt.emit(ReviewReferences{})
			}
			return false, nil
		}
		if err := opt.synchronize(root, m, changes); err != nil {
			return false, err
		}
		if opt.Command == "sync" {
			state.Synced = pretty(m.Config)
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
		return len(m.findings) > 0 || len(m.permissions) > 0 || len(changes) > 0 || len(pending) > 0, nil
	}
	return false, nil
}
