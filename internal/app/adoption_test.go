package app_test

import (
	"errors"
	"io/fs"
	"slices"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

const studio = `{"version":1,"name":"studio","root":"root","namingRules":{"word":"[a-z]+"},"types":{
 "root":{"kind":"folder","requires":{"Client Work":"work"}},
 "work":{"kind":"folder","requires":{"Notes":"notes"}},
 "notes":{"kind":"folder","accepts":["note"]},
 "note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/word"}}}}`

func TestAdoptionRecordsTheReviewedLayoutButLeavesProvisioningToSync(t *testing.T) {
	svc := treeService(map[string]string{"input": studio, "study/meetings/a": "keep"})
	target := app.Target{Path: "study", ConfigPath: "input"}
	preview := svc.Run(app.Request{Command: "adopt", Target: target, DryRun: true})
	notes := app.Adoption{Resource: "notes", Path: "Client Work/Notes", Origin: "configured"}
	if preview.Err != nil || preview.Changed || !slices.Contains(preview.Items, any(notes)) {
		t.Fatalf("preview: %+v", preview)
	}
	for _, path := range []string{"study/spaces.json", "study/.spaces"} {
		if _, err := svc.Files.Lookup(path); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("preview wrote %s: %v", path, err)
		}
	}
	adopted := svc.Run(app.Request{Command: "adopt", Target: target})
	if adopted.Err != nil || !adopted.Changed {
		t.Fatalf("adopt: %+v", adopted)
	}
	if data, err := svc.Files.ReadFile("study/.spaces/snapshot.json"); err != nil || len(data) == 0 {
		t.Fatalf("missing snapshot: %v", err)
	}
	if _, err := svc.Files.Lookup("study/Client Work"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("adoption created a user folder: %v", err)
	}
	space := app.Target{Path: "study"}
	if got := svc.Sync(space); got.Err != nil {
		t.Fatal(got.Err)
	}
	if info, err := svc.Files.Lookup("study/Client Work/Notes"); err != nil || !info.IsDir() {
		t.Fatalf("missing notes: %v", err)
	}
	got := svc.Check(space)
	if got.Err != nil || !got.Drift || !slices.Equal(got.Items, []any{app.FileFinding{Path: "meetings", Reason: "no_matching_type"}}) {
		t.Fatalf("check: %+v", got)
	}
	if data, err := svc.Files.ReadFile("study/meetings/a"); err != nil || string(data) != "keep" {
		t.Fatalf("existing content: %q, %v", data, err)
	}
}

func TestAdoptionRefusesABlockedFolderBeforeRecordingABaseline(t *testing.T) {
	svc := treeService(map[string]string{"input": studio, "study/Client Work": "keep"})
	result := svc.Run(app.Request{Command: "adopt", Target: app.Target{Path: "study", ConfigPath: "input"}})
	if app.FailureCodeOf(result.Err) != app.ResourceConflict || result.Changed {
		t.Fatalf("adopt: %+v", result)
	}
	for _, path := range []string{"study/spaces.json", "study/.spaces"} {
		if _, err := svc.Files.Lookup(path); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("failed adoption wrote %s: %v", path, err)
		}
	}
}
