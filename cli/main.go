package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/spf13/pflag"
	"golang.org/x/sys/unix"
)

const usage = "Usage: spaces {list|inspect|check|plan|init|adopt|sync|migrate|rollback} [target] [options]"

type options struct {
	command, target       string
	templates             []string
	directoriesOnly, diff bool
}

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "spaces:", err)
		os.Exit(2)
	}
	os.Exit(code)
}

func run(args []string) (int, error) {
	var opt options
	flags := pflag.NewFlagSet("spaces", pflag.ContinueOnError)
	help := flags.BoolP("help", "h", false, "Show usage")
	version := flags.Bool("version", false, "Show version")
	flags.StringArrayVar(&opt.templates, "template", nil, "Template to include during init or adopt (repeatable)")
	flags.BoolVar(&opt.directoriesOnly, "directories-only", false, "Create missing directories without installing or updating files")
	flags.BoolVar(&opt.diff, "diff", false, "Preview proposed managed text")
	if err := flags.Parse(args); err != nil {
		return 0, err
	}
	if *help {
		fmt.Println(usage)
		fmt.Print(flags.FlagUsages())
		return 0, nil
	}
	if *version {
		fmt.Println("spaces 0.1.0")
		return 0, nil
	}
	opt.command = flags.Arg(0)
	opt.target = "."
	if flags.NArg() == 2 {
		opt.target = flags.Arg(1)
	}
	switch opt.command {
	case "list", "inspect", "check", "plan", "init", "adopt", "sync", "migrate", "rollback":
	default:
		return 0, errors.New(usage)
	}
	switch {
	case flags.NArg() > 2:
		return 0, errors.New(usage)
	case opt.diff && opt.command != "plan":
		return 0, errors.New("--diff requires plan")
	case opt.directoriesOnly && opt.command != "sync":
		return 0, errors.New("--directories-only requires sync")
	case len(opt.templates) > 0 && opt.command != "init" && opt.command != "adopt":
		return 0, errors.New("--template requires init or adopt")
	}

	return opt.execute()
}

func (opt options) execute() (int, error) {
	registry := map[string]registration{}
	if path := os.Getenv("SPACES_REGISTRY"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return 0, err
		}
		if err = json.Unmarshal(data, &registry); err != nil || registry == nil {
			return 0, fmt.Errorf("invalid registry: %s", path)
		}
	}
	if opt.command == "list" {
		for _, name := range slices.Sorted(maps.Keys(registry)) {
			fmt.Println(name, registry[name].Root)
		}
		return 0, nil
	}
	root, item, err := resolveTarget(registry, opt.target)
	if err != nil {
		return 0, err
	}
	m, err := loadManifest(root, item, opt)
	if err != nil || opt.command == "adopt" {
		return 0, err
	}

	switch opt.command {
	case "init", "sync", "migrate", "rollback":
		fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return 0, err
		}
		defer unix.Close(fd)
		if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
			return 0, fmt.Errorf("lock %s: %w", root, err)
		}
	}
	return opt.apply(root, m)
}

func (opt options) apply(root string, m manifest) (int, error) {
	state, err := loadState(root)
	if err != nil {
		return 0, err
	}
	if opt.command == "rollback" {
		return 0, state.rollback(root, m)
	}
	pending, err := state.pendingVersions(root, m)
	if err != nil {
		return 0, err
	}
	for i, moves := range pending {
		for _, move := range moves {
			fmt.Printf("move v%d %s -> %s\n", len(state.History)+i+1, move.From, move.To)
		}
	}
	if len(pending) > 0 && opt.command == "sync" {
		return 0, errors.New("pending moves require explicit migration")
	}
	changes, err := inspectTree(root, m, state)
	if err != nil {
		return 0, err
	}
	if opt.command == "migrate" || opt.command == "sync" || opt.command == "init" {
		for _, change := range changes {
			if change.status == "conflict" {
				return 0, fmt.Errorf("conflicting resource: %s", change.path)
			}
		}
		if opt.command == "migrate" {
			return 0, state.migrate(root, pending)
		}
		if err := synchronize(root, m, state, changes, opt.directoriesOnly); err != nil {
			return 0, err
		}
	}
	for _, change := range changes {
		change.report(root, m, opt)
	}
	if opt.command == "check" && (len(changes) > 0 || len(pending) > 0) {
		return 1, nil
	}
	return 0, nil
}
