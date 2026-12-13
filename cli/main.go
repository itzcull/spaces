package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/git"
	"github.com/itzcull/spaces/internal/journal"
	"github.com/itzcull/spaces/internal/workspace"
	"github.com/spf13/pflag"
)

//go:embed version.txt
var cliVersion string

//go:embed templates/SKILL.md
var maintenance string

//go:embed templates/space.md
var spacePolicy string

//go:embed templates/decision.md
var defaultDecision string

//go:embed all:skills
var bundles embed.FS

var commands = map[string]string{
	"doctor":             "Diagnose this root only; use check --recursive for descendants",
	"migration create":   "NAME Scaffold a manual transition",
	"migration generate": "NAME Write a reviewable layout transition",
	"migration list":     "List versions and local recovery status",
	"migration show":     "VERSION Inspect a single version",
	"migration plan":     "Check pending moves and references without writing",
	"migration apply":    "Apply reviewed versions",
	"migration rollback": "Reverse the latest eligible local version",
	"meeting filename":   "YYYY-MM-DD TITLE Print the configured filename without creating a note",
	"decision create":    "TITLE Create a numbered proposal",
	"decision list":      "List decisions in numeric order",
	"decision show":      "ID Read a record with history links",
	"decision supersede": "OLD --with NEW Link two records without removing text",
	"repo add":           "URL [--branch NAME] Register a project without cloning",
	"repo remove":        "NAME Stop managing a project; keep local work",
	"repo list":          "List declared projects offline",
	"repo status":        "Inspect checkout state without fetching",
	"repo sync":          "Clone missing or fast-forward clean default branches",
	"skill add":          "SOURCE [--ref REV] [--path DIR] Register a local or pinned Git skill",
	"skill remove":       "NAME Stop managing a custom skill; keep its files",
	"skill list":         "Show selected sources and local installation state",
	"skill sync":         "Install declared skills only",
	"list":               "List registered spaces",
	"inspect":            "Show observed differences without changes",
	"check":              "Report drift without writing (exit 1 for drift)",
	"plan":               "Preview changes; --diff includes managed text",
	"init":               "Create a new space at PATH",
	"adopt":              "Record a baseline without moving content; --config replaces inference, even with only a name",
	"sync":               "Provision declared resources without moving knowledge",
	"migrate":            "Apply pending moves explicitly",
	"rollback":           "Undo the latest eligible local migration",
	"config show":        "Print effective configuration",
	"config validate":    "Validate configuration without writing",
	"config diff":        "Compare desired intent with the saved snapshot",
}

var flagCommands = map[string][]string{
	"diff":             {"plan"},
	"template":         {"init", "adopt"},
	"dry-run":          {"adopt"},
	"recursive":        {"list", "check", "plan", "sync"},
	"fresh":            {"sync"},
	"directories-only": {"sync"},
	"ref":              {"skill add"},
	"path":             {"skill add"},
	"branch":           {"repo add"},
	"with":             {"decision supersede"},
}

func supportsFlag(command, name string) bool {
	allowed := flagCommands[name]
	if len(allowed) == 0 || command == "" {
		return true
	}
	for _, candidate := range allowed {
		if candidate == command || strings.HasPrefix(candidate, command+" ") {
			return true
		}
	}
	return false
}

type result struct {
	Phase        string `json:"phase,omitempty"`
	Outcome      string `json:"outcome"`
	Recovery     string `json:"recovery,omitempty"`
	Details      any    `json:"details,omitempty"`
	changed      bool
	NotProcessed []string    `json:"notProcessed,omitempty"`
	ErrorCode    failureCode `json:"errorCode,omitempty"`
	Retryable    bool        `json:"retryable,omitempty"`
	Code         int         `json:"code"`
	Error        string      `json:"error,omitempty"`
	Root         string      `json:"root,omitempty"`
	Source       string      `json:"source,omitempty"`
	Data         any         `json:"data,omitempty"`
	Items        []any       `json:"items"`
}
type options struct {
	Service
	registry                    map[string]registration
	dryRun                      bool
	recursive, preflight        bool
	fresh                       bool
	with                        string
	branch                      string
	command, target, configPath string
	ref, skillPath              string
	templates, args             []string
	directoriesOnly, diff, json bool
	out                         *result
}

func (o options) emit(item any, line string) {
	if o.json {
		o.out.Items = append(o.out.Items, item)
	} else {
		fmt.Println(line)
	}
}
func (o options) data(v any) {
	o.out.Data = v
	if !o.json {
		if s, ok := v.(string); ok {
			fmt.Println(s)
			return
		}
		b, _ := json.MarshalIndent(v, "", "  ")
		fmt.Println(string(b))
	}
}

func main() {
	o := options{Service: Service{Layouts: workspace.Local{}, Now: time.Now, Sources: git.Sources{}, Locks: workspace.Local{}, Journals: journal.Store{}, Locations: workspace.Local{}, Files: workspace.Local{}, Templates: Templates{Maintenance: maintenance, Policy: spacePolicy, Decision: defaultDecision}, Bundles: bundles}, out: &result{Items: []any{}}}
	code, err := o.run(os.Args[1:])
	o.out.finish(code, err)
	if err != nil && !o.json {
		fmt.Fprintln(os.Stderr, "spaces:", err)
	}
	if o.json {
		_ = json.NewEncoder(os.Stdout).Encode(o.out)
	}
	os.Exit(o.out.Code)
}

func selector(target *string) func(string) error {
	return func(value string) error {
		if value == "" || *target != "" {
			return fail(invalidSelector, "provide one nonempty selector; do not repeat --config or --space")
		}
		*target = value
		return nil
	}
}

func (o *options) run(args []string) (int, error) {
	flags := pflag.NewFlagSet("spaces", pflag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.StringVar(&o.skillPath, "path", "", "Relative Git skill directory")
	flags.StringVar(&o.ref, "ref", "", "Git revision for skill add")
	flags.StringVar(&o.branch, "branch", "", "Default branch for repo add")
	flags.StringVar(&o.with, "with", "", "Replacement ID for decision supersede")
	flags.BoolVar(&o.fresh, "fresh", false, "Provision a new sync target without historical content")
	flags.BoolVar(&o.recursive, "recursive", false, "Include declared descendants for list, plan, check or sync")
	help := flags.BoolP("help", "h", false, "Show usage")
	version := flags.Bool("version", false, "Show version")
	flags.BoolVar(&o.json, "json", false, "Return one JSON result")
	var space string
	flags.Func("config", "Explicit declaration `path`", selector(&o.configPath))
	flags.Func("space", "Registered `name`", selector(&space))
	flags.StringArrayVar(&o.templates, "template", nil, "Legacy template for init or adopt (repeatable)")
	flags.BoolVar(&o.directoriesOnly, "directories-only", false, "Create missing directories only")
	flags.BoolVar(&o.dryRun, "dry-run", false, "Preview adoption without writing files")
	flags.BoolVar(&o.diff, "diff", false, "Preview proposed managed text")
	if err := flags.Parse(args); err != nil {
		// Parsing stops at the first invalid flag, which can precede --json.
		for i := 0; i < len(args); i++ {
			arg := args[i]
			if strings.HasPrefix(arg, "--") {
				if f := flags.Lookup(strings.TrimPrefix(arg, "--")); f != nil && f.NoOptDefVal == "" {
					i++
					continue
				}
			}
			if arg == "--" {
				break
			}
			if arg == "--json" {
				o.json = true
			}
			if v, ok := strings.CutPrefix(arg, "--json="); ok {
				if b, e := strconv.ParseBool(v); e == nil {
					o.json = b
				}
			}
		}
		return 0, err
	}
	if *version {
		o.data("spaces " + strings.TrimSpace(cliVersion))
		return 0, nil
	}
	o.command = flags.Arg(0)
	rest := flags.Args()
	if len(rest) > 0 {
		rest = rest[1:]
	}
	if _, ok := commands[o.command]; !ok && len(rest) > 0 {
		o.command += " " + rest[0]
		rest = rest[1:]
	}
	if *help {
		lines := []string{"Usage: spaces COMMAND [target] [options] (default: current directory)"}
		for _, k := range sortedKeys(commands) {
			if o.command == "" || k == o.command || strings.HasPrefix(k, o.command+" ") {
				lines = append(lines, k+"  "+commands[k])
			}
		}
		if len(lines) == 1 {
			return 0, fmt.Errorf("unknown command %q", o.command)
		}
		switch o.command {
		case "init", "adopt":
			lines = append(lines, "Example: spaces "+o.command+" ./study --config ./study.json",
				"Use a positional target with --config. Do not combine --space with --config.")
		case "skill remove":
			lines = append(lines, "To restore spaces-decisions, remove conventions.decisions.skill from the configuration, then run spaces skill sync.")
		case "sync":
			lines = append(lines, "Use --recursive, --fresh or --directories-only separately.")
		}
		flags.VisitAll(func(flag *pflag.Flag) { flag.Hidden = !supportsFlag(o.command, flag.Name) })
		o.data(strings.Join(lines, "\n") + "\n" + flags.FlagUsages())
		return 0, nil
	}
	if _, ok := commands[o.command]; !ok {
		return 0, fmt.Errorf("unknown command %q; run spaces --help", o.command)
	}
	var flagErr error
	flags.Visit(func(flag *pflag.Flag) {
		if !supportsFlag(o.command, flag.Name) {
			flagErr = fmt.Errorf("--%s does not apply to %s; see spaces %s --help", flag.Name, o.command, o.command)
		}
	})
	if flagErr != nil {
		return 0, flagErr
	}
	if o.recursive && (o.directoriesOnly || o.fresh) || o.fresh && o.directoriesOnly {
		return 0, errors.New("use --recursive, --fresh or --directories-only separately")
	}
	switch o.command {
	case "migration apply":
		o.command = "migrate"
	case "migration rollback":
		o.command = "rollback"
	case "meeting filename":
		if len(rest) != 2 {
			return 0, fmt.Errorf("expected meeting filename YYYY-MM-DD TITLE")
		}
		o.args = rest
		rest = nil
	case "migration create", "migration generate", "migration show", "skill add", "skill remove", "repo add", "repo remove", "decision create", "decision show", "decision supersede":
		if len(rest) != 1 {
			return 0, fmt.Errorf("expected one argument for %s", o.command)
		}
		o.args = rest
		rest = nil
	}
	if o.configPath != "" && (o.command == "init" || o.command == "adopt") && (len(rest) == 0 || space != "") {
		return 0, fail(invalidSelector, "use spaces %s TARGET --config INPUT with a positional name or path, not --space", o.command)
	}
	o.target = "."
	if len(rest) > 1 || (space != "" && (len(rest) > 0 || o.configPath != "")) || o.configPath != "" && len(rest) > 0 && o.command != "init" && o.command != "adopt" {
		return 0, fail(invalidSelector, "conflicting selectors or extra arguments")
	}
	if len(rest) > 0 {
		o.target = rest[0]
	}
	if o.configPath != "" && len(rest) == 0 {
		// A configuration directory is a path, even if its basename is registered.
		path, err := o.Locations.Absolute(o.configPath)
		if err != nil {
			return 0, err
		}
		o.configPath = path
		o.target = filepath.Dir(path)
	}
	if space != "" {
		o.target = space
	}
	registry := map[string]registration{}
	path, data, err := o.Locations.Registry()
	if err != nil {
		return 0, err
	}
	if path != "" {
		if json.Unmarshal(data, &registry) != nil || registry == nil {
			return 0, fmt.Errorf("invalid registry: %s", path)
		}
	}
	o.registry = registry
	if space != "" && registry[space].Root == "" {
		return 0, fail(invalidSelector, "unknown space %s", space)
	}
	if o.command == "list" && o.recursive && len(rest) == 0 && space == "" && o.configPath == "" && len(registry) > 0 {
		var roots []node
		for _, name := range sortedKeys(registry) {
			root, item, err := o.resolveTarget(registry, name)
			if err != nil {
				return 0, err
			}
			roots = append(roots, node{Name: name, Path: root, item: item})
		}
		return o.tree(roots)
	}
	if o.command == "list" && !o.recursive {
		if o.target != "" && (space != "" || o.configPath != "" || len(rest) > 0) {
			return 0, fail(invalidSelector, "list requires --recursive to select a root")
		}
		for _, name := range sortedKeys(registry) {
			p := registry[name].Root
			o.emit(map[string]string{"name": name, "path": p}, name+" "+p)
		}
		return 0, nil
	}
	root, item, err := o.resolveTarget(registry, o.target)
	if err != nil {
		return 0, err
	}
	if o.recursive {
		return o.tree([]node{{Path: root, item: item, configPath: o.configPath}})
	}
	if o.command == "doctor" {
		return o.doctor(root, item)
	}
	return o.execute(root, item)
}

func (opt options) execute(root string, item registration) (code int, resultErr error) {
	opt.out.Root = root
	m, err := loadManifest(root, item, opt)
	if err != nil {
		return 0, err
	}
	if err := opt.protectChildren(root, m); err != nil {
		return 0, err
	}
	opt.out.Source = m.Source
	if m.Source == "" {
		opt.out.Source = "host registry"
	}
	switch opt.command {
	case "adopt":
		if opt.dryRun {
			if opt.json {
				if m.Config != nil {
					opt.data(m.Config)
				} else {
					opt.data(m)
				}
			} else {
				fmt.Println("Preview only:", root)
			}
		} else {
			opt.data("Adopted " + root + "; review with spaces plan")
		}
		return 0, nil
	case "meeting filename":
		if m.Config == nil {
			return 0, errors.New("meeting filenames require version 1")
		}
		name, err := m.Config.meetingFilename(opt.args[0], opt.args[1])
		if err != nil {
			return 0, err
		}
		opt.data(name)
		return 0, nil
	case "config show":
		if m.Config != nil {
			opt.data(m.Config)
		} else {
			opt.data(m)
		}
		return 0, nil
	case "config validate":
		if m.Config != nil {
			if err := m.Config.validateSources(root, opt.Service); err != nil {
				return 0, err
			}
			prior, err := baseline(opt.Files, root)
			if err != nil {
				return 0, err
			}
			if err := m.Config.validateDecisionChange(opt.Files, root, prior); err != nil {
				return 0, err
			}
		}
		opt.data("valid")
		return 0, nil
	}
	switch opt.command {
	case "migration create", "migration generate", "init", "sync", "migrate", "rollback", "decision create", "decision supersede", "repo sync", "repo add", "repo remove", "skill add", "skill remove", "skill sync":
		unlock, err := opt.Locks.Lock(root)
		if unlock != nil {
			defer func() {
				if err := unlock(); err != nil {
					resultErr = errors.Join(resultErr, fmt.Errorf("close lock for %s: %w", root, err))
				}
			}()
		}
		if errors.Is(err, app.ErrBusy) {
			return 0, fail(lockBusy, "space is busy: %s; retry after the current operation finishes", root)
		}
		if err != nil {
			return 0, err
		}
	}
	if m.Source == "" && (opt.command == "repo add" || opt.command == "repo remove" || opt.command == "skill add" || opt.command == "skill remove") {
		section := strings.Fields(opt.command)[0] + "s"
		for _, key := range sortedKeys(opt.registry) {
			if opt.registry[key].Root == item.Root {
				return 0, fmt.Errorf("read-only host source; edit %s.declaration.%s in the host configuration", key, section)
			}
		}
		return 0, fmt.Errorf("edit %s in the host declaration for %s", section, root)
	}
	if strings.HasPrefix(opt.command, "repo ") {
		if m.Config == nil {
			return 0, errors.New("repo commands require version 1")
		}
		if opt.command == "repo add" || opt.command == "repo remove" {
			return 0, opt.repoEdit(root, m)
		}
		if opt.command == "repo list" {
			opt.listRepositories(m.Config)
			return 0, nil
		}
		if opt.command == "repo status" {
			_, err := opt.previewRepositories(root, m.Config)
			return 0, err
		}
	}
	if strings.HasPrefix(opt.command, "skill ") && m.Config == nil {
		return 0, errors.New("skill commands require version 1")
	}
	if opt.command == "skill add" || opt.command == "skill remove" {
		return 0, opt.skillEdit(root, m)
	}
	if m.Config != nil {
		if err := m.loadTransitions(opt.Files, root); err != nil {
			return 0, fail(migrationHistory, "%w", err)
		}
		if err := opt.protectChildren(root, m); err != nil {
			return 0, err
		}
		if opt.command == "sync" || opt.preflight {
			if _, err := m.Config.decisionTemplate(opt.Files, root, opt.Templates); err != nil {
				return 0, err
			}
		}
		m.Fresh = opt.fresh
	}
	if opt.command == "migration list" || opt.command == "migration show" {
		s, err := opt.loadState(root)
		if err != nil {
			return 0, err
		}
		return 0, opt.history(root, m, s)
	}
	if m.draft() {
		return 0, fail(migrationHistory, "unfinished migration draft; review operations, set draft=false and update the snapshot before applying")
	}
	if opt.command == "migration create" || opt.command == "migration generate" {
		if m.Config == nil {
			return 0, errors.New("generation requires version 1")
		}
		s, err := opt.loadState(root)
		if err != nil {
			return 0, err
		}
		if err := s.verifyHistory(m); err != nil {
			return 0, err
		}
		return 0, opt.generate(root, m, s)
	}
	if m.Config != nil {
		moves, err := opt.compare(root, m.Config)
		if err != nil || opt.command == "config diff" {
			return 0, err
		}
		if moves {
			if opt.preflight {
				return 0, errors.New("unreviewed relocation")
			}
			switch opt.command {
			case "sync", "migrate", "repo sync", "decision create", "decision supersede":
				return 0, errors.New("layout changed; generate and review a migration first")
			case "check", "doctor":
				return 1, nil
			case "plan":
				opt.command = "migration plan"
				return opt.apply(root, m)
			}
		}
	} else if opt.command == "config diff" {
		return 0, errors.New("config diff requires version 1")
	}
	if m.Config != nil && (opt.command == "check" || opt.command == "doctor") {
		if info, e := opt.Files.Checked(root, m.Config.Layout["decisions"]); e == nil && info != nil && !info.IsDir() {
			opt.emit(map[string]string{"path": m.Config.Layout["decisions"], "status": "conflict"}, "conflict "+m.Config.Layout["decisions"])
			return 1, nil
		}
		if _, err := opt.loadState(root); err != nil {
			return 0, err
		}
		records, err := m.Config.decisions(opt.Files, root)
		if err != nil {
			return 0, err
		}
		if err := verifyDecisionLinks(records); err != nil {
			return 0, err
		}
	}
	if strings.HasPrefix(opt.command, "decision ") {
		if m.Config == nil {
			return 0, errors.New("decisions require version 1")
		}
		var journal *state
		if opt.command == "decision create" || opt.command == "decision supersede" {
			s, e := opt.loadJournal(root)
			if e != nil {
				return 0, e
			}
			if s.PendingLink != nil && opt.command != "decision supersede" {
				return 0, s.PendingLink.interrupted()
			}
			journal = s
			pending, e := s.pendingVersions(opt.Layouts, root, m)
			if e != nil {
				return 0, e
			}
			if len(pending) > 0 {
				return 0, errors.New("pending migration")
			}
		}
		return 0, opt.decision(root, m.Config, journal)
	}
	return opt.apply(root, m)
}

func (opt options) apply(root string, m manifest) (int, error) {
	state, err := opt.loadState(root)
	if err != nil {
		return 0, err
	}
	skillsOnly := opt.command == "skill sync"
	if m.Config != nil && opt.command != "rollback" && opt.command != "migrate" && opt.command != "repo sync" && opt.command != "migration plan" {
		if err := opt.prepareSkills(root, &m, state); err != nil {
			return 0, err
		}
		if opt.command == "skill list" {
			return 0, nil
		}
		if opt.command == "skill sync" {
			m.Directories = nil
			opt.command = "sync"
		}
	}
	if opt.command == "rollback" {
		outcome, err := state.rollback(opt.Layouts, root, m)
		if outcome.Version != 0 {
			opt.out.Data = outcome
			opt.out.changed = len(outcome.Restored) > 0
			if !opt.json {
				for _, path := range outcome.Restored {
					fmt.Printf("restored %s\n", path)
				}
				if err == nil {
					fmt.Printf("rolled back v%d\n", outcome.Version)
				}
			}
		}
		return 0, err
	}
	pending, err := state.pendingVersions(opt.Layouts, root, m)
	if err != nil {
		return 0, err
	}
	if opt.command == "doctor" && len(state.History) > 0 {
		last := state.History[len(state.History)-1]
		if len(last.Before) > 0 {
			if _, err := last.reverseMoves(opt.Layouts, root); err != nil {
				opt.emit(map[string]string{"path": root, "status": "rollback blocked: " + err.Error(), "action": "preserve later edits and review migration list"}, "rollback blocked: "+err.Error())
			}
		}
	}
	for i, moves := range pending {
		for _, move := range moves {
			line := fmt.Sprintf("move v%d %s -> %s", len(state.History)+i+1, move.From, move.To)
			if opt.command == "doctor" {
				opt.emit(map[string]string{"path": move.From, "status": line, "action": "review migration plan"}, line)
			} else {
				opt.emit(move, line)
			}
		}
	}
	if (opt.command == "migration plan" || opt.command == "plan" && !opt.preflight) && len(pending) > 0 && m.Config != nil {
		if err := opt.references(root, m.Config, pending); err != nil {
			return 0, err
		}
	}
	if opt.command == "migration plan" {
		return 0, nil
	}
	if len(pending) > 0 && (opt.preflight || opt.command == "sync" || opt.command == "repo sync") {
		return 0, errors.New("pending moves require explicit migration")
	}
	if opt.command == "repo sync" {
		return 0, opt.syncRepositories(root, m.Config)
	}
	repoDrift := false
	includeRepos := m.Config != nil && !skillsOnly && opt.command != "migrate"
	changes, err := inspectTree(opt.Files, root, m, state)
	changes = append(changes, m.PendingSkills...)
	if err != nil {
		return 0, err
	}
	if opt.preflight || opt.command == "migrate" || opt.command == "sync" || opt.command == "init" {
		for _, change := range changes {
			if change.status == "conflict" {
				return 0, &pathConflict{path: change.path}
			}
		}
		if opt.preflight {
			return 0, opt.preflightRepositories(root, m.Config)
		}
		if opt.command == "migrate" {
			completed, err := state.migrate(opt.Layouts, root, pending)
			if err != nil {
				opt.out.changed = len(completed) > 0
				opt.out.Data = map[string][]string{"completed": completed}
				return 0, fail(migrationHistory, "review migration history before retrying: %w", err)
			}
			if len(completed) > 0 && m.Config != nil {
				opt.emit(map[string]string{"status": "review_references"}, "Review the references from migration plan. Check does not validate Markdown links.")
			}
			return 0, nil
		}
		if includeRepos {
			if err := opt.syncRepositories(root, m.Config); err != nil {
				return 0, err
			}
		}
		completed, err := synchronize(opt.Files, root, m, state, changes, opt.directoriesOnly)
		if err != nil {
			for _, c := range completed {
				c.report(root, m, opt)
			}
			return 0, err
		}
	}
	for _, change := range changes {
		if opt.command == "plan" && change.status == "missing" && moveDestination(pending, change.path) {
			continue
		}
		change.report(root, m, opt)
	}
	if includeRepos && opt.command != "sync" && opt.command != "init" {
		repoDrift, err = opt.previewRepositories(root, m.Config)
		if err != nil {
			return 0, err
		}
	}
	if (opt.command == "check" || opt.command == "doctor") && (repoDrift || len(changes) > 0 || len(pending) > 0) {
		return 1, nil
	}
	return 0, nil
}
