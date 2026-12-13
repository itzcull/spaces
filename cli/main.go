package main

import (
	"embed"
	"os"
	"time"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/cli"
	"github.com/itzcull/spaces/internal/git"
	"github.com/itzcull/spaces/internal/journal"
	"github.com/itzcull/spaces/internal/workspace"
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

func main() {
	local := workspace.Local{}
	service := app.Service{
		Layouts: local, Locations: local, Files: local, Locks: local,
		Journals: journal.Store{}, Sources: git.Sources{}, Now: time.Now,
		Templates: app.Templates{Maintenance: maintenance, Policy: spacePolicy, Decision: defaultDecision},
		Bundles:   bundles,
	}
	os.Exit(cli.Run(service, os.Args[1:], cliVersion))
}
