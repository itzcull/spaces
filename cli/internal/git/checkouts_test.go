package git_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/git"
	"github.com/itzcull/spaces/internal/repository"
)

func TestInspectionReportsLocalChangesWithoutTheRemote(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	local := git.Checkouts{Root: root}
	project := app.Checkout{Path: "projects/tools", URL: "file://" + root + "/offline", Branch: "main"}
	dir := filepath.Join(root, project.Path)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main", dir)
	run("-C", dir, "remote", "add", "origin", project.URL)
	for _, name := range []string{"tracked", "local"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("work"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run("-C", dir, "add", "tracked")

	got, err := local.Inspect(project)
	if err != nil {
		t.Fatal(err)
	}
	want := repository.Observation{Status: "dirty", Tracked: true, Untracked: true}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
