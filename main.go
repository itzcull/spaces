package main

import (
	"embed"
	"os"
	"runtime/debug"
	"strings"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/cli"
	"github.com/itzcull/spaces/internal/github"
	"github.com/itzcull/spaces/internal/journal"
	"github.com/itzcull/spaces/internal/workspace"
)

func cliVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" || info.Main.Version == "(devel)" {
		return "dev"
	}
	return strings.TrimPrefix(info.Main.Version, "v")
}

//go:embed registry/registry.json registry/spaces/*/spaces.json registry/types/*/*.json
var published embed.FS

func main() {
	local := workspace.Local{}
	store := journal.Store{}
	service := app.Service{
		Registry: published.ReadFile, OpenGitHub: github.OpenRegistry,
		Layouts: local, Locations: local, Files: local, Locks: local,
		Journals: store, Approvals: store, Hooks: local, Processes: local, LookupEnv: os.LookupEnv,
	}
	os.Exit(cli.Run(service, os.Args[1:], cliVersion()))
}
