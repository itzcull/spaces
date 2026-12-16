package tests_test

import (
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

func TestRecursiveSyncChecksEveryRootBeforeWritingAndKeepsRulesLocal(t *testing.T) {
	s := start(t)
	const child = "lab/projects/apollo"
	const rig = child + "/rig"
	write(t, "lab/spaces.json", `{
  "version":1,"name":"lab","root":"root","types":{
    "root":{"kind":"folder","requires":{"parent":"empty","projects":"projects","ignored":"ignored"}},
    "empty":{"kind":"folder","accepts":[]},
    "projects":{"kind":"folder","accepts":[]},
    "ignored":{"kind":"folder","requires":{"test":"empty"}}
  },"exclude":["cache","ignored"]
}`)
	write(t, child+"/spaces.json", `{
  "version":1,"name":"mission","root":"root","types":{
    "root":{"kind":"folder","requires":{"cache":"notes"}},
    "notes":{"kind":"folder","accepts":[]}
  }
}`)
	must(t, os.Mkdir(child+"/.git", 0755))
	write(t, rig+"/spaces.json", "invalid")
	write(t, "lab/cache/sub/spaces.json", "invalid")
	write(t, "lab/ignored/spaces.json", "invalid")
	write(t, "outside/spaces.json", "invalid")
	must(t, os.Symlink(s.base+"/outside", "lab/link"))

	if items := s.json(0, "list", "lab").Items; len(items) != 1 || items[0]["name"] != "lab" {
		t.Fatalf("local list: %+v", items)
	}
	discovery := s.json(2, "sync", "lab", "--recursive")
	if discovery.Phase != "discovery" || discovery.ErrorCode != "child_conflict" || discovery.Root != s.base+"/"+rig {
		t.Fatalf("discovery: %+v", discovery)
	}
	absent(t, "lab/parent")
	s.run(0, "sync", "lab")
	s.run(0, "check", "lab")
	folders(t, "lab/parent")
	absent(t, child+"/cache", "lab/ignored/test")

	write(t, rig+"/spaces.json", `{
  "version":1,"name":"rig","root":"root","types":{
    "root":{"kind":"folder","requires":{"parts":"parts"}},
    "parts":{"kind":"folder","accepts":[]}
  }
}`)
	spaces := s.json(0, "list", "lab", "--recursive").Items
	if len(spaces) != 3 || spaces[0]["name"] != "lab" || spaces[1]["name"] != "mission" || spaces[2]["name"] != "rig" || spaces[2]["parent"] != s.base+"/"+child || spaces[2]["parent"] != spaces[1]["path"] {
		t.Fatalf("tree: %+v", spaces)
	}
	checks := s.json(1, "check", "lab", "--recursive").Items
	if len(checks) != 3 || checks[0]["outcome"] != "success" || checks[1]["outcome"] != "drift" || checks[2]["outcome"] != "drift" {
		t.Fatalf("checks: %+v", checks)
	}
	s.run(0, "plan", "lab", "--recursive")
	absent(t, child+"/cache", rig+"/parts")

	write(t, rig+"/parts", "local")
	conflict := s.json(2, "sync", "lab", "--recursive")
	if conflict.Phase != "preflight" || conflict.Root != s.base+"/"+rig || conflict.ErrorCode != "resource_conflict" || conflict.Details["path"] != "parts" {
		t.Fatalf("preflight: %+v", conflict)
	}
	absent(t, child+"/cache")
	if read(t, rig+"/parts") != "local" {
		t.Fatal("overwrote a local file")
	}
	must(t, os.Remove(rig+"/parts"))
	s.run(0, "sync", "lab", "--recursive")
	folders(t, child+"/cache", rig+"/parts")
	absent(t, child+"/parent", rig+"/cache", "lab/ignored/test")
	s.run(0, "check", "lab", "--recursive")
	s.run(0, "doctor", "lab")
}

func TestAnUnmanagedFolderHidesItsContentsButCannotBeASymlink(t *testing.T) {
	s := start(t)
	write(t, "library/spaces.json", `{
  "version":1,"name":"library","root":"library","types":{
    "library":{"kind":"folder","requires":{"repos":"collection"}},
    "collection":{"kind":"folder","requires":{"sample":"repository"}},
    "repository":{"kind":"folder"}
  }
}`)
	write(t, "library/repos/sample/spaces.json", "invalid")
	write(t, "library/repos/sample/private/spaces.json", "invalid")
	s.run(0, "config", "validate", "library")
	s.run(0, "sync", "library", "--recursive")
	s.run(0, "check", "library", "--recursive")
	must(t, os.Rename("library/repos/sample", "repository"))
	must(t, os.Symlink(s.base+"/repository", "library/repos/sample"))
	s.run(2, "sync", "library")
	if read(t, "repository/spaces.json") != "invalid" {
		t.Fatal("changed unmanaged declaration")
	}
}

func TestRequiredPathsCannotCrossIntoAnotherSpaceOrFollowLinks(t *testing.T) {
	s := start(t)
	write(t, "lab/spaces.json", `{
  "version":1,"name":"lab","root":"root","types":{
    "root":{"kind":"folder","requires":{"first":"empty","projects":"projects"}},
    "empty":{"kind":"folder","accepts":[]},
    "projects":{"kind":"folder","requires":{"apollo":"child"}},
    "child":{"kind":"folder","requires":{"private":"empty"}}
  },"exclude":["cache","ignored"]
}`)
	write(t, "lab/projects/apollo/spaces.json", study)
	s.run(2, "config", "validate", "lab")
	s.run(2, "sync", "lab")
	absent(t, "lab/first", "lab/projects/apollo/private")

	write(t, "study/spaces.json", `{
  "version":1,"name":"study","root":"root","types":{
    "root":{"kind":"folder","requires":{"first":"empty","repos":"repos"}},
    "empty":{"kind":"folder","accepts":[]},
    "repos":{"kind":"folder","requires":{"link":"link"}},
    "link":{"kind":"folder","requires":{"escape":"empty"}}
  }
}`)
	must(t, os.Mkdir("study/repos", 0755))
	must(t, os.Mkdir("outside", 0755))
	must(t, os.Symlink(s.base+"/outside", "study/repos/link"))
	s.run(2, "config", "validate", "study")
	s.run(2, "sync", "study")
	absent(t, "study/first", "outside/escape")
	must(t, os.Symlink(s.base+"/outside", "link"))
	s.run(2, "sync", "link")
	absent(t, "outside/spaces.json")
}

func TestEquivalentFolderNamesStopSyncBeforeAnyWrites(t *testing.T) {
	s := start(t)
	write(t, "aliases/spaces.json", `{
  "version":1,"name":"aliases","root":"root","types":{
    "root":{"kind":"folder","requires":{"first":"empty","Café":"empty","CAFE\u0301":"empty"}},
    "empty":{"kind":"folder","accepts":[]}
  }
}`)
	s.run(2, "sync", "aliases")
	absent(t, "aliases/first", "aliases/Café")
}

type busySpace struct {
	app.RootLocker
	path string
}

func (b busySpace) Lock(root string) (func() error, error) {
	if root == b.path {
		return nil, app.ErrBusy
	}
	return b.RootLocker.Lock(root)
}

func TestRecursiveSyncReportsTheFailedRootAndOnlyUnprocessedSpaces(t *testing.T) {
	s := start(t)
	for _, path := range []string{"lab", "lab/alpha", "lab/beta", "lab/gamma"} {
		write(t, path+"/spaces.json", study)
	}
	busy := s.base + "/lab/alpha"
	local := s.service.Locks
	s.service.Locks = busySpace{local, busy}
	result := s.json(2, "sync", "lab", "--recursive")
	want := []string{s.base + "/lab/beta", s.base + "/lab/gamma"}
	if result.Outcome != "partial" || result.Root != busy || result.Phase != "execution" || !slices.Equal(result.NotProcessed, want) {
		t.Fatalf("partial sync: %+v", result)
	}
	if len(result.Items) != 2 || result.Items[0]["outcome"] != "success" || result.Items[1]["errorCode"] != "lock_busy" || result.Items[1]["retryable"] != true {
		t.Fatalf("results: %+v", result.Items)
	}
	contains(t, result.Error, "not processed: "+strings.Join(want, ", "))
	folders(t, "lab/Notes")
	absent(t, "lab/alpha/Notes", "lab/beta/Notes", "lab/gamma/Notes")
	s.service.Locks = busySpace{local, s.base + "/lab/gamma"}
	human := s.run(2, "sync", "lab", "--recursive")
	contains(t, human.out, "failed "+s.base+"/lab/gamma")
	if strings.Contains(human.err, "not processed:") {
		t.Fatalf("no spaces remain after gamma: %s", human.err)
	}
	folders(t, "lab/alpha/Notes", "lab/beta/Notes")
	absent(t, "lab/gamma/Notes")
}

func TestDoctorDistinguishesMissingFoldersUnexpectedFilesAndInvalidConfiguration(t *testing.T) {
	s := start(t)
	write(t, "lab/spaces.json", study)
	write(t, "lab/unexpected", "keep")
	report := s.json(1, "doctor", "lab")
	if len(report.Items) != 2 {
		t.Fatalf("warnings: %+v", report.Items)
	}
	for _, item := range report.Items {
		path, _ := item["path"].(string)
		want := map[string]string{"Notes": "review plan and local changes", "unexpected": "review the folder and content type"}
		if item["severity"] != "warning" || item["action"] != want[path] {
			t.Fatalf("warning: %+v", item)
		}
	}
	write(t, "lab/spaces.json", "invalid")
	contains(t, s.run(2, "doctor", "lab").out, "review config validate and plan")
	absent(t, "lab/Notes")
}

func TestAnUnreadableRequiredDocumentIsNotAHealthySpace(t *testing.T) {
	s := start(t)
	write(t, "lab/spaces.json", `{"version":1,"name":"lab","root":"home","types":{
 "home":{"kind":"folder","requires":{"links.md":"index"}},
 "index":{"kind":"file","extensions":["md"],"requires":{"sections":["Links"]}}}}`)
	write(t, "lab/links.md", "# Links")
	s.service.Files = unreadableNote{s.service.Files}
	for _, recursive := range []bool{false, true} {
		got := s.service.Check(app.Target{Path: "lab", Recursive: recursive})
		if got.Err == nil || got.Changed {
			t.Fatalf("unreadable document: %+v", got)
		}
	}
}

func TestAnUnmanagedRootDoesNotDiscoverNestedDeclarations(t *testing.T) {
	s := start(t)
	write(t, "lab/spaces.json", `{"version":1,"name":"lab","root":"home","types":{"home":{"kind":"folder"}}}`)
	write(t, "lab/private/spaces.json", "invalid")
	s.run(0, "check", "lab", "--recursive")
	if list := s.json(0, "list", "lab", "--recursive").Items; len(list) != 1 || list[0]["name"] != "lab" {
		t.Fatalf("discovered unmanaged roots: %+v", list)
	}
}

func TestSyncRejectsLinkedDeclarationsAndSnapshots(t *testing.T) {
	s := start(t)
	write(t, "input", study)
	must(t, os.Mkdir("lab", 0755))
	must(t, os.Symlink(s.base+"/input", "lab/spaces.json"))
	got := s.json(2, "sync", "lab", "--recursive")
	if got.Root != s.base+"/lab" || got.Phase != "discovery" {
		t.Fatalf("linked declaration: %+v", got)
	}
	must(t, os.Remove("lab/spaces.json"))
	write(t, "lab/spaces.json", study)
	must(t, os.Mkdir("lab/.spaces", 0755))
	must(t, os.Symlink(s.base+"/input", "lab/.spaces/snapshot.json"))
	contains(t, s.run(2, "sync", "lab").err, "linked path")
	absent(t, "lab/Notes", "state")
}

func TestInvalidInputsNeverFallBackToDefaultInitialization(t *testing.T) {
	s := start(t)
	write(t, "input", "not JSON")
	failed := s.run(2, "init", "lab space", "--config", "input")
	if strings.Contains(failed.err, "try spaces init") {
		t.Fatalf("invalid input treated as implicit declaration: %s", failed.err)
	}
	s.run(2, "init", "input/nested")
	contains(t, s.run(2, "sync", "input").err, "expected a directory")
	absent(t, "lab space")
}

type readOnlySnapshot struct{ app.Files }

func (f readOnlySnapshot) CreateFile(path string, data []byte) error {
	if strings.HasSuffix(path, "/.spaces/snapshot.json") {
		return fs.ErrPermission
	}
	return f.Files.CreateFile(path, data)
}

func TestInitReportsPartialCreationWhenTheSnapshotCannotBeSaved(t *testing.T) {
	s := start(t)
	s.service.Files = readOnlySnapshot{s.service.Files}
	write(t, "input", study)
	result := s.json(2, "init", "lab", "--config", "input")
	if result.Outcome != "partial" {
		t.Fatalf("snapshot write failed after creating the declaration: %+v", result)
	}
	equalJSON(t, read(t, "lab/spaces.json"), study)
	absent(t, "lab/.spaces/snapshot.json", "lab/Notes")
}

func TestRecursiveDiscoveryLooksInsideUnrecognizedFolders(t *testing.T) {
	s := start(t)
	write(t, "lab/spaces.json", study)
	write(t, "lab/unlisted/project/spaces.json", study)
	items := s.json(0, "list", "lab", "--recursive").Items
	if len(items) != 2 || items[1]["path"] != s.base+"/lab/unlisted/project" {
		t.Fatalf("missing nested project: %+v", items)
	}
}
