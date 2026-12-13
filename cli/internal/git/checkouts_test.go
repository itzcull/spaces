package git_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/git"
	"github.com/itzcull/spaces/internal/repository"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	if _, err := git.Run(dir, args...); err != nil {
		t.Fatal(err)
	}
}

func TestCloneRejectsAChildSpaceWithoutLeavingFiles(t *testing.T) {
	root := t.TempDir()
	run(t, root, "init", "-q", "-b", "main", "source")
	source := filepath.Join(root, "source")
	if err := os.WriteFile(filepath.Join(source, "space.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	run(t, source, "add", "space.json")
	run(t, source, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-qm", "declare space")

	local := git.Checkouts{Root: root}
	createdParent, err := local.Clone(app.Checkout{Path: "projects/tools", URL: "file://" + source, Branch: "main"})
	if err == nil || !strings.Contains(err.Error(), "space declaration") || !createdParent {
		t.Fatalf("expected rejection after creating projects, got createdParent=%v, error=%v", createdParent, err)
	}
	if entries, err := os.ReadDir(filepath.Join(root, "projects")); err != nil || len(entries) != 0 {
		t.Fatalf("expected an empty projects directory, got %v, %v", entries, err)
	}
}

func TestInspectionReportsLocalChangesWithoutTheRemote(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	local := git.Checkouts{Root: root}
	project := app.Checkout{Path: "projects/tools", URL: "file://" + root + "/offline", Branch: "main"}
	dir := filepath.Join(root, project.Path)
	run(t, root, "init", "-q", "-b", "main", dir)
	run(t, dir, "remote", "add", "origin", project.URL)
	for _, name := range []string{"tracked", "local"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("work"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run(t, dir, "add", "tracked")

	got, err := local.Inspect(project)
	if err != nil {
		t.Fatal(err)
	}
	want := repository.Observation{Status: "dirty", Tracked: true, Untracked: true}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
