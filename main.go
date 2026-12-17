package main

import (
	"os"
	"runtime/debug"
	"strings"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/cli"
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

func main() {
	local := workspace.Local{}
	service := app.Service{
		Layouts: local, Locations: local, Files: local, Locks: local,
		Journals: journal.Store{}, Approvals: journal.Store{}, Hooks: local,
	}
	os.Exit(cli.Run(service, os.Args[1:], cliVersion()))
}
