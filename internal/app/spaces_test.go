package app_test

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/itzcull/spaces/internal/app"
)

type memorySpace struct {
	fstest.MapFS
	journal []byte
}

func (m *memorySpace) service() app.Service {
	return app.Service{Layouts: memoryLayouts{space: m}, Files: m, Locations: m, Locks: m, Journals: m}
}

func (m *memorySpace) SpacesHome() (string, error)          { return "spaces", nil }
func (m *memorySpace) Absolute(p string) (string, error)    { return path.Clean(p), nil }
func (m *memorySpace) Canonical(p string) (string, error)   { return p, nil }
func (m *memorySpace) SameFile(a, b fs.FileInfo) bool       { return a.Sys() == b.Sys() }
func (m *memorySpace) Lookup(p string) (fs.FileInfo, error) { return m.Stat(p) }
func (m *memorySpace) Checked(root, relative string) (fs.FileInfo, error) {
	info, err := m.Lookup(path.Join(root, relative))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return info, err
}
func (m *memorySpace) CreateRoot(p string) error {
	if _, err := m.Stat(p); err == nil {
		return fs.ErrExist
	}
	return m.EnsureDir(p)
}
func (m *memorySpace) EnsureDir(p string) error {
	m.MapFS[p] = &fstest.MapFile{Mode: fs.ModeDir | 0755}
	return nil
}
func (m *memorySpace) CreateFile(p string, data []byte) error {
	if _, err := m.Stat(p); err == nil {
		return fs.ErrExist
	}
	return m.Replace(p, data, 0644)
}
func (m *memorySpace) Replace(p string, data []byte, mode fs.FileMode) error {
	m.MapFS[p] = &fstest.MapFile{Data: data, Mode: mode}
	return nil
}
func (m *memorySpace) Lock(string) (func() error, error) { return func() error { return nil }, nil }
func (m *memorySpace) Open(string) (app.Journal, error) {
	return app.Journal{Data: m.journal, Save: func(data []byte, empty bool) error {
		m.journal = data
		return nil
	}}, nil
}

func study() *memorySpace {
	return &memorySpace{MapFS: fstest.MapFS{
		"study/spaces.json": {Data: []byte(`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"guide":"work"}},"work":{"kind":"folder","accepts":[]}}}`)},
	}}
}

func TestSyncDoesNotDiscardRetiredRulesFromTheSavedBaseline(t *testing.T) {
	space := study()
	const previous = `{"history":[],"synced":{
		"version":1,"name":"study","root":"root","patterns":{"word":"[a-z]+"},
		"types":{"root":{"kind":"folder","pattern":"word","accepts":[]}}
	}}`
	space.journal = []byte(previous)
	got := space.service().Sync(app.Target{Path: "study"})
	if app.FailureCodeOf(got.Err) != app.MigrationHistory || got.Changed {
		t.Fatalf("sync: %+v", got)
	}
	if string(space.journal) != previous || space.MapFS["study/guide"] != nil {
		t.Fatal("sync replaced the saved rules or created a folder")
	}
}

func TestPlanAndCheckLeaveTheSpaceUnchangedUntilSync(t *testing.T) {
	space := study()
	service := space.service()
	target := app.Target{Path: "study"}
	plan := service.Plan(target)
	if plan.Err != nil || plan.Root != "study" || len(plan.Items) != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	finding, ok := plan.Items[0].(app.ResourceFinding)
	if !ok || finding.Status != "mkdir" || finding.Path != "guide" {
		t.Fatalf("finding: %+v", plan.Items)
	}
	check := service.Check(target)
	if check.Err != nil || !check.Drift || len(space.MapFS) != 1 || space.journal != nil {
		t.Fatalf("check: %+v, space: %+v", check, space)
	}
	synced := service.Sync(target)
	if synced.Err != nil || !synced.Changed || !space.MapFS["study/guide"].Mode.IsDir() {
		t.Fatalf("sync: %+v", synced)
	}
	if got := service.Check(target); got.Err != nil || got.Drift {
		t.Fatalf("check after sync: %+v", got)
	}
}

func TestUnsupportedWriteModesCannotFallBackToAFullSync(t *testing.T) {
	for _, request := range []app.Request{
		{Command: "unknown"},
		{Command: "sync", Moves: []string{"old=new"}},
		{Command: "adopt", Target: app.Target{Recursive: true}},
		{Command: "sync", DryRun: true},
		{Command: "init", Fresh: true},
		{Command: "sync", Fresh: true, Target: app.Target{Recursive: true}},
	} {
		space := study()
		request.Path = "study"
		report := space.service().Run(request)
		if report.Err == nil || report.Root != "" || len(space.MapFS) != 1 || space.journal != nil {
			t.Errorf("expected to reject %+v before opening the space, got %+v", request, report)
		}
	}
}

func TestSyncStopsIfANewFileBlocksAFolderAfterTheFirstWrite(t *testing.T) {
	space := study()
	space.MapFS["study/spaces.json"].Data = []byte(`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"a":"empty","b":"empty"}},"empty":{"kind":"folder","accepts":[]}}}`)
	svc := space.service()
	svc.Files = editingSpace{space}
	got := svc.Sync(app.Target{Path: "study"})
	if app.FailureCodeOf(got.Err) != app.ResourceConflict || !got.Changed || len(got.Items) != 1 {
		t.Fatalf("expected partial sync, got %+v", got)
	}
	if string(space.MapFS["study/b"].Data) != "local" {
		t.Fatal("sync replaced local content")
	}
}

type editingSpace struct{ *memorySpace }

func (m editingSpace) EnsureDir(p string) error {
	m.MapFS["study/b"] = &fstest.MapFile{Data: []byte("local")}
	return m.memorySpace.EnsureDir(p)
}

type memoryLayouts struct {
	app.LayoutStore
	space *memorySpace
}

func (m memoryLayouts) Walk(root string, visit fs.WalkDirFunc) error {
	return fs.WalkDir(m.space.MapFS, root, visit)
}

func treeService(files map[string]string) app.Service {
	space := &memorySpace{MapFS: fstest.MapFS{}}
	for name, text := range files {
		space.MapFS[name] = &fstest.MapFile{Data: []byte(text)}
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			// Give each directory an identity for SameFile.
			space.MapFS[dir] = &fstest.MapFile{Mode: fs.ModeDir | 0755, Sys: dir}
		}
	}
	return space.service()
}

func listedPaths(t *testing.T, report app.Report) []string {
	t.Helper()
	if report.Err != nil {
		t.Fatal(report.Err)
	}
	var paths []string
	for _, item := range report.Items {
		paths = append(paths, item.(app.SpaceNode).Path)
	}
	return paths
}

const emptySpace = `{"version":1,"name":"lab","root":"tree","types":{"tree":{"kind":"folder","accepts":["tree"]}}}`

func TestRecursiveListFindsSpacesAtAnyDepth(t *testing.T) {
	service := treeService(map[string]string{
		"lab/spaces.json":                         emptySpace,
		"lab/projects/apollo/spaces.json":         emptySpace,
		"lab/projects/apollo/a/b/rig/spaces.json": emptySpace,
		"lab/projects/notes/today.md":             "text",
	})
	got := listedPaths(t, service.Run(app.Request{Command: "list", Target: app.Target{Path: "lab", Recursive: true}}))
	want := []string{"lab", "lab/projects/apollo", "lab/projects/apollo/a/b/rig"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRecursiveListUsesEachSpacesOwnExclusions(t *testing.T) {
	service := treeService(map[string]string{
		"lab/spaces.json":                      `{"version":1,"name":"lab","root":"tree","types":{"tree":{"kind":"folder","accepts":["tree"]}},"exclude":["cache","tmp/work"]}`,
		"lab/.git/backup/spaces.json":          "invalid",
		"lab/.spaces/backup/spaces.json":       "invalid",
		"lab/cache/ignored/spaces.json":        "invalid",
		"lab/tmp/work/spaces.json":             "invalid",
		"lab/tmp/workshop/spaces.json":         emptySpace,
		"lab/.agents/spaces.json":              emptySpace,
		"lab/repos/checkout/.git/HEAD":         "ref",
		"lab/repos/checkout/spaces.json":       emptySpace,
		"lab/repos/checkout/cache/spaces.json": emptySpace,
		"lab/scratch/spaces.json":              emptySpace,
	})
	got := listedPaths(t, service.Run(app.Request{Command: "list", Target: app.Target{Path: "lab", Recursive: true}}))
	want := []string{"lab", "lab/.agents", "lab/repos/checkout", "lab/repos/checkout/cache", "lab/scratch", "lab/tmp/workshop"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestRecursiveCheckEnforcesANestedDeclaration(t *testing.T) {
	service := treeService(map[string]string{
		"lab/spaces.json":                 emptySpace,
		"lab/projects/apollo/spaces.json": `{"version":1,"name":"apollo","root":"root","types":{"root":{"kind":"folder","requires":{"reports":"empty"}},"empty":{"kind":"folder","accepts":[]}}}`,
	})
	if got := service.Check(app.Target{Path: "lab"}); got.Err != nil || got.Drift {
		t.Fatalf("root only: %+v", got)
	}
	got := service.Check(app.Target{Path: "lab", Recursive: true})
	if got.Err != nil || !got.Drift || len(got.Items) != 2 {
		t.Fatalf("recursive: %+v", got)
	}
	apollo := got.Items[1].(*app.Report)
	if apollo.Root != "lab/projects/apollo" || !apollo.Drift {
		t.Fatalf("nested space: %+v", apollo)
	}
}

func TestRecursiveCheckRefusesAnInvalidNestedDeclaration(t *testing.T) {
	service := treeService(map[string]string{
		"lab/spaces.json":        emptySpace,
		"lab/apollo/spaces.json": `{"unknown":true}`,
	})
	got := service.Check(app.Target{Path: "lab", Recursive: true})
	if app.FailureCodeOf(got.Err) != app.ChildConflict || got.Root != "lab/apollo" || got.Phase != "discovery" {
		t.Fatalf("got %+v", got)
	}
}
