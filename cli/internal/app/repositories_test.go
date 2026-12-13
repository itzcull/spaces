package app_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/repository"
)

type localCheckouts map[string]repository.Observation

func (local localCheckouts) Inspect(checkout app.Checkout) (repository.Observation, error) {
	if observed, ok := local[checkout.Path]; ok {
		return observed, nil
	}
	return repository.Observation{Status: "missing"}, nil
}

func TestPreflightRejectsTheWholeBatchWhenTheLastCheckoutHasAConflict(t *testing.T) {
	declared := map[string]app.Checkout{
		"api":   {Path: "projects/api"},
		"tools": {Path: "projects/tools"},
	}
	local := localCheckouts{"projects/tools": {Status: "behind", ConflictPath: "cache"}}

	plan, err := app.PreflightRepositories(declared, local)
	var conflict *app.UpdateConflict
	if len(plan) != 0 || !errors.As(err, &conflict) || conflict.Path != "projects/tools" || conflict.ConflictPath != "cache" {
		t.Fatalf("expected no work and a conflict with projects/tools/cache, got %v, %v", plan, err)
	}
}

func TestPlanReportsEveryCheckoutInNameOrderEvenWhenAnUpdateIsBlocked(t *testing.T) {
	declared := map[string]app.Checkout{
		"tools": {Path: "projects/tools"},
		"api":   {Path: "projects/api"},
		"docs":  {Path: "projects/docs"},
	}
	local := localCheckouts{
		"projects/api":   {Status: "behind", ConflictPath: "cache"},
		"projects/tools": {Status: "dirty", Tracked: true, Untracked: true},
	}

	got, err := app.PlanRepositories(declared, local)
	if err != nil {
		t.Fatal(err)
	}
	want := []app.RepositoryFinding{
		{Name: "api", Checkout: declared["api"], Finding: repository.Finding{
			Observation: repository.Observation{Status: "blocked", ConflictPath: "cache"}, Drift: true,
		}},
		{Name: "docs", Checkout: declared["docs"], Finding: repository.Finding{
			Observation: repository.Observation{Status: "missing"}, Action: "clone", Drift: true,
		}},
		{Name: "tools", Checkout: declared["tools"], Finding: repository.Finding{Observation: local["projects/tools"]}},
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
