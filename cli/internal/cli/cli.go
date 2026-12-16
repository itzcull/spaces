package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/itzcull/spaces/internal/app"
	"github.com/spf13/pflag"
)

func Run(service app.Service, args []string, version string) int {
	var o options
	report := o.run(service, args, version)
	receipt := o.render(&report)
	if err := report.Err; err != nil && !o.json {
		fmt.Fprintln(os.Stderr, "spaces:", err)
	}
	if o.json {
		_ = json.NewEncoder(os.Stdout).Encode(receipt)
	}
	return receipt.Code
}

var commands = map[string]string{
	"content create":     "TYPE \"Title\" Create a file from a template",
	"doctor":             "Diagnose this root only; use check --recursive for descendants",
	"migration create":   "NAME Scaffold a manual transition",
	"migration generate": "NAME --move FROM=TO Write a reviewable layout transition",
	"migration list":     "List versions and local recovery status",
	"migration show":     "VERSION Inspect a single version",
	"migration plan":     "Check pending moves and references without writing",
	"migration apply":    "Apply reviewed versions",
	"migration rollback": "Reverse the latest eligible local version",
	"list":               "List registered spaces",
	"inspect":            "Show observed differences without changes",
	"check":              "Report drift without writing (exit 1 for drift)",
	"plan":               "Preview missing folders and pending moves",
	"init":               "Create a new space at PATH",
	"adopt":              "Record a baseline without moving content",
	"sync":               "Create missing declared folders",
	"migrate":            "Apply pending moves explicitly",
	"rollback":           "Undo the latest eligible local migration",
	"config show":        "Print effective configuration",
	"config validate":    "Validate configuration without writing",
	"config diff":        "Compare desired intent with the saved snapshot",
}

var flagCommands = map[string][]string{
	"move":             {"migration generate"},
	"template":         {"content create"},
	"folder":           {"content create"},
	"dry-run":          {"adopt"},
	"recursive":        {"list", "check", "plan", "sync"},
	"fresh":            {"sync"},
	"directories-only": {"sync"},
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
	app.Request
	json bool
}

func (o *options) run(service app.Service, args []string, cliVersion string) app.Report {
	data, err := o.parse(args, cliVersion)
	if err != nil || data != nil {
		return app.Report{Data: data, Err: err}
	}
	return service.Run(o.Request)
}

func selector(target *string) func(string) error {
	return func(value string) error {
		if value == "" || *target != "" {
			return app.SelectorError("provide one nonempty selector; do not repeat --config or --space")
		}
		*target = value
		return nil
	}
}

func (o *options) parse(args []string, cliVersion string) (any, error) {
	flags := pflag.NewFlagSet("spaces", pflag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	flags.BoolVar(&o.Fresh, "fresh", false, "Provision a new sync target without historical content")
	flags.BoolVar(&o.Recursive, "recursive", false, "Include nested spaces for list, plan, check or sync")
	help := flags.BoolP("help", "h", false, "Show usage")
	version := flags.Bool("version", false, "Show version")
	flags.BoolVar(&o.json, "json", false, "Return one JSON result")
	var space string
	flags.StringArrayVar(&o.Moves, "move", nil, "Map a required folder path FROM=TO; repeat for separate moves")
	flags.StringVar(&o.Template, "template", "", "Template name for content create")
	flags.StringVar(&o.Folder, "folder", "", "Relative folder path for content create")
	flags.Func("config", "Select spaces.json or supply input for init or adopt", selector(&o.ConfigPath))
	flags.Func("space", "Registered `name`", selector(&space))
	flags.BoolVar(&o.DirectoriesOnly, "directories-only", false, "Create missing directories only")
	flags.BoolVar(&o.DryRun, "dry-run", false, "Preview adoption without writing files")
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
		for _, k := range slices.Sorted(maps.Keys(commands)) {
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
	case "content create":
		if len(rest) != 2 {
			return nil, errors.New("expected content create TYPE \"Title\"")
		}
		o.Argument, o.Title = rest[0], rest[1]
		rest = nil
	case "migration apply":
		o.Command = "migrate"
	case "migration rollback":
		o.Command = "rollback"
	case "migration create", "migration generate", "migration show":
		if len(rest) != 1 {
			return nil, fmt.Errorf("expected one argument for %s", o.Command)
		}
		o.Argument = rest[0]
		rest = nil
	}
	if o.ConfigPath != "" && (o.Command == "init" || o.Command == "adopt") && (len(rest) == 0 || space != "") {
		return nil, app.SelectorError("use spaces %s TARGET --config INPUT with a positional name or path, not --space", o.Command)
	}
	if len(rest) > 1 || space != "" && (len(rest) > 0 || o.ConfigPath != "") || o.ConfigPath != "" && len(rest) > 0 && o.Command != "init" && o.Command != "adopt" {
		return nil, app.SelectorError("conflicting selectors or extra arguments")
	}
	if len(rest) > 0 {
		if rest[0] == "" {
			return nil, errors.New("empty space root")
		}
		o.Path = rest[0]
	}
	o.Space = space
	return nil, nil
}
