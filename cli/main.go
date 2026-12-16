package main

import (
	_ "embed"
	"os"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/cli"
	"github.com/itzcull/spaces/internal/journal"
	"github.com/itzcull/spaces/internal/workspace"
)

//go:embed version.txt
var cliVersion string

//go:embed templates/space.md
var spacePolicy string

func main() {
	local := workspace.Local{}
	service := app.Service{
		Layouts: local, Locations: local, Files: local, Locks: local,
		Journals:  journal.Store{},
		Templates: app.Templates{Policy: spacePolicy},
	}
	os.Exit(cli.Run(service, os.Args[1:], cliVersion))
}
