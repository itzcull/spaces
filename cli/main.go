package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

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

type options struct {
	Request
	json, diff bool
}

func (o *options) run(service Service, args []string) Report {
	data, err := o.parse(args)
	if err != nil || data != nil {
		return Report{Data: data, Err: err}
	}
	return service.Run(o.Request)
}

func main() {
	var o options
	service := Service{Layouts: workspace.Local{}, Now: time.Now, Sources: git.Sources{}, Locks: workspace.Local{}, Journals: journal.Store{}, Locations: workspace.Local{}, Files: workspace.Local{}, Templates: Templates{Maintenance: maintenance, Policy: spacePolicy, Decision: defaultDecision}, Bundles: bundles}
	report := o.run(service, os.Args[1:])
	receipt := o.render(&report)
	if err := report.Err; err != nil && !o.json {
		fmt.Fprintln(os.Stderr, "spaces:", err)
	}
	if o.json {
		_ = json.NewEncoder(os.Stdout).Encode(receipt)
	}
	os.Exit(receipt.Code)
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

func (o *options) parse(args []string) (any, error) {
	flags := pflag.NewFlagSet("spaces", pflag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.StringVar(&o.SkillPath, "path", "", "Relative Git skill directory")
	flags.StringVar(&o.Ref, "ref", "", "Git revision for skill add")
	flags.StringVar(&o.Branch, "branch", "", "Default branch for repo add")
	flags.StringVar(&o.With, "with", "", "Replacement ID for decision supersede")
	flags.BoolVar(&o.Fresh, "fresh", false, "Provision a new sync target without historical content")
	flags.BoolVar(&o.Recursive, "recursive", false, "Include declared descendants for list, plan, check or sync")
	help := flags.BoolP("help", "h", false, "Show usage")
	version := flags.Bool("version", false, "Show version")
	flags.BoolVar(&o.json, "json", false, "Return one JSON result")
	var space string
	flags.Func("config", "Explicit declaration `path`", selector(&o.ConfigPath))
	flags.Func("space", "Registered `name`", selector(&space))
	flags.StringArrayVar(&o.TemplateNames, "template", nil, "Legacy template for init or adopt (repeatable)")
	flags.BoolVar(&o.DirectoriesOnly, "directories-only", false, "Create missing directories only")
	flags.BoolVar(&o.DryRun, "dry-run", false, "Preview adoption without writing files")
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
		return nil, err
	}
	if *version {
		return "spaces " + strings.TrimSpace(cliVersion), nil
	}
	o.Command = flags.Arg(0)
	rest := flags.Args()
	if len(rest) > 0 {
		rest = rest[1:]
	}
	if _, ok := commands[o.Command]; !ok && len(rest) > 0 {
		o.Command += " " + rest[0]
		rest = rest[1:]
	}
	if *help {
		lines := []string{"Usage: spaces COMMAND [target] [options] (default: current directory)"}
		for _, k := range sortedKeys(commands) {
			if o.Command == "" || k == o.Command || strings.HasPrefix(k, o.Command+" ") {
				lines = append(lines, k+"  "+commands[k])
			}
		}
		if len(lines) == 1 {
			return nil, fmt.Errorf("unknown command %q", o.Command)
		}
		switch o.Command {
		case "init", "adopt":
			lines = append(lines, "Example: spaces "+o.Command+" ./study --config ./study.json",
				"Use a positional target with --config. Do not combine --space with --config.")
		case "skill remove":
			lines = append(lines, "To restore spaces-decisions, remove conventions.decisions.skill from the configuration, then run spaces skill sync.")
		case "sync":
			lines = append(lines, "Use --recursive, --fresh or --directories-only separately.")
		}
		flags.VisitAll(func(flag *pflag.Flag) { flag.Hidden = !supportsFlag(o.Command, flag.Name) })
		return strings.Join(lines, "\n") + "\n" + flags.FlagUsages(), nil
	}
	if _, ok := commands[o.Command]; !ok {
		return nil, fmt.Errorf("unknown command %q; run spaces --help", o.Command)
	}
	var flagErr error
	flags.Visit(func(flag *pflag.Flag) {
		if !supportsFlag(o.Command, flag.Name) {
			flagErr = fmt.Errorf("--%s does not apply to %s; see spaces %s --help", flag.Name, o.Command, o.Command)
		}
	})
	if flagErr != nil {
		return nil, flagErr
	}
	if o.Recursive && (o.DirectoriesOnly || o.Fresh) || o.Fresh && o.DirectoriesOnly {
		return nil, errors.New("use --recursive, --fresh or --directories-only separately")
	}
	switch o.Command {
	case "migration apply":
		o.Command = "migrate"
	case "migration rollback":
		o.Command = "rollback"
	case "meeting filename":
		if len(rest) != 2 {
			return nil, fmt.Errorf("expected meeting filename YYYY-MM-DD TITLE")
		}
		o.Argument, o.Title = rest[0], rest[1]
		rest = nil
	case "migration create", "migration generate", "migration show", "skill add", "skill remove", "repo add", "repo remove", "decision create", "decision show", "decision supersede":
		if len(rest) != 1 {
			return nil, fmt.Errorf("expected one argument for %s", o.Command)
		}
		o.Argument = rest[0]
		rest = nil
	}
	if o.ConfigPath != "" && (o.Command == "init" || o.Command == "adopt") && (len(rest) == 0 || space != "") {
		return nil, fail(invalidSelector, "use spaces %s TARGET --config INPUT with a positional name or path, not --space", o.Command)
	}
	if len(rest) > 1 || space != "" && (len(rest) > 0 || o.ConfigPath != "") || o.ConfigPath != "" && len(rest) > 0 && o.Command != "init" && o.Command != "adopt" {
		return nil, fail(invalidSelector, "conflicting selectors or extra arguments")
	}
	if len(rest) > 0 {
		if rest[0] == "" {
			return nil, errors.New("empty space root")
		}
		o.Target = rest[0]
	}
	o.Space = space
	return nil, nil
}
