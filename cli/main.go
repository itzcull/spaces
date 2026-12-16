package main

import (
	"os"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/cli"
	"github.com/itzcull/spaces/internal/journal"
	"github.com/itzcull/spaces/internal/workspace"
)

var cliVersion = "dev"

func main() {
	local := workspace.Local{}
	service := app.Service{
		Layouts: local, Locations: local, Files: local, Locks: local,
		Journals: journal.Store{},
	}
	os.Exit(cli.Run(service, os.Args[1:], cliVersion))
}
