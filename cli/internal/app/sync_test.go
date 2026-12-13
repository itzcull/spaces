package app_test

import (
	"errors"
	"testing"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/repository"
)

type workspace struct {
	localCheckouts
	afterFetch localCheckouts
}

func (w workspace) Status(c app.Checkout) repository.Observation {
	observed, _ := w.Inspect(c)
	return observed
}

func (w workspace) Clone(c app.Checkout) (bool, error) {
	w.localCheckouts[c.Path] = repository.Observation{Status: "clean"}
	return true, nil
}

func (w workspace) Fetch(c app.Checkout) error {
	if next, ok := w.afterFetch[c.Path]; ok {
		w.localCheckouts[c.Path] = next
	}
	return nil
}

func (w workspace) FastForward(c app.Checkout) (string, string, error) {
	if path := w.Status(c).ConflictPath; path != "" {
		return "", "", &app.UpdateConflict{Path: c.Path, ConflictPath: path}
	}
	w.localCheckouts[c.Path] = repository.Observation{Status: "clean"}
	return "old", "new", nil
}

func TestSyncDoesNotCloneWhenALaterCheckoutHasAConflict(t *testing.T) {
	declared := map[string]app.Checkout{
		"api":   {Path: "projects/api"},
		"tools": {Path: "projects/tools"},
	}
	local := localCheckouts{"projects/tools": {Status: "behind", ConflictPath: "cache"}}

	plan, err := app.SyncRepositories(declared, workspace{localCheckouts: local})
	if _, cloned := local["projects/api"]; cloned {
		t.Fatal("cloned api despite a conflict in tools")
	}
	var conflict *app.UpdateConflict
	if len(plan) != 0 || !errors.As(err, &conflict) || conflict.Path != "projects/tools" || conflict.ConflictPath != "cache" {
		t.Fatalf("expected no work and a conflict with projects/tools/cache, got %v, %v", plan, err)
	}
}

func TestSyncReportsProgressWhenFetchRevealsAConflict(t *testing.T) {
	declared := map[string]app.Checkout{
		"api":   {Path: "projects/api"},
		"docs":  {Path: "projects/docs"},
		"tools": {Path: "projects/tools"},
		"web":   {Path: "projects/web"},
	}
	local := workspace{
		localCheckouts: localCheckouts{
			"projects/docs":  {Status: "clean"},
			"projects/tools": {Status: "unknown"},
		},
		afterFetch: localCheckouts{
			"projects/docs":  {Status: "behind"},
			"projects/tools": {Status: "behind", ConflictPath: "cache"},
		},
	}

	results, err := app.SyncRepositories(declared, local)
	var conflict *app.UpdateConflict
	if !errors.As(err, &conflict) || len(results) != 4 {
		t.Fatalf("expected a conflict and four results, got %+v, %v", results, err)
	}
	if results[0].Status != "cloned" || !results[0].CreatedParent {
		t.Errorf("missing clone receipt: %+v", results[0])
	}
	if results[1].Status != "advanced" || results[1].Before != "old" || results[1].After != "new" {
		t.Errorf("missing commit IDs: %+v", results[1])
	}
	if results[2].Status != "failed" || results[2].ConflictPath != "cache" {
		t.Errorf("missing conflict: %+v", results[2])
	}
	if results[3].Status != "not_processed" || local.Status(declared["web"]).Status != "missing" {
		t.Errorf("expected web to remain absent: %+v", results[3])
	}
}

func TestSyncPreservesWorkThatAppearsDuringFetch(t *testing.T) {
	tools := app.Checkout{Path: "projects/tools"}
	work := repository.Observation{Status: "dirty", Untracked: true}
	local := workspace{
		localCheckouts: localCheckouts{tools.Path: {Status: "behind"}},
		afterFetch:     localCheckouts{tools.Path: work},
	}

	results, err := app.SyncRepositories(map[string]app.Checkout{"tools": tools}, local)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || !results[0].Skipped || results[0].Observation != work || local.Status(tools) != work {
		t.Fatalf("expected to skip the dirty checkout and preserve the work, got %+v", results)
	}
}
