package app_test

import (
	"errors"
	"io/fs"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/itzcull/spaces/internal/app"
)

type memorySpace struct {
	fstest.MapFS
	journal []byte
}

func (m *memorySpace) service() app.Service {
	return app.Service{Files: m, Locations: m, Locks: m, Journals: m}
}

func (m *memorySpace) Registry() (string, []byte, error) {
	return "registry", []byte(`{"study":{"root":"study"}}`), nil
}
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
func (m *memorySpace) SkillDirectory(root, p string) (fs.FS, error) {
	return fs.Sub(m.MapFS, path.Join(root, p))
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
		"study/space.json": {Data: []byte(`{"templates":[],"files":{"guide":"first"}}`)},
	}}
}

func TestPlanAndCheckLeaveTheSpaceUnchangedUntilSync(t *testing.T) {
	space := study()
	service := space.service()
	target := app.Target{Space: "study"}
	plan := service.Plan(target)
	if plan.Err != nil || plan.Root != "study" || len(plan.Items) != 1 {
		t.Fatalf("plan: %+v", plan)
	}
	finding, ok := plan.Items[0].(app.ResourceFinding)
	if !ok || finding.Status != "create" || finding.Path != "guide" {
		t.Fatalf("finding: %+v", plan.Items)
	}
	check := service.Check(target)
	if check.Err != nil || !check.Drift || len(space.MapFS) != 1 || space.journal != nil {
		t.Fatalf("check: %+v, space: %+v", check, space)
	}
	synced := service.Sync(target)
	if synced.Err != nil || !synced.Changed || string(space.MapFS["study/guide"].Data) != "first" {
		t.Fatalf("sync: %+v", synced)
	}
	if got := service.Check(target); got.Err != nil || got.Drift {
		t.Fatalf("check after sync: %+v", got)
	}
}

func TestUnsupportedWriteModesCannotFallBackToAFullSync(t *testing.T) {
	for _, request := range []app.Request{
		{Command: "sync", DryRun: true},
		{Command: "init", DirectoriesOnly: true},
		{Command: "sync", Fresh: true, DirectoriesOnly: true},
	} {
		space := study()
		request.Path = "study"
		report := space.service().Run(request)
		if report.Err == nil || report.Root != "" || len(space.MapFS) != 1 || space.journal != nil {
			t.Errorf("expected to reject %+v before opening the space, got %+v", request, report)
		}
	}
}

func TestSyncPreservesAnEditMadeWhileCreatingAnotherResource(t *testing.T) {
	space := study()
	service := space.service()
	target := app.Target{Path: "study"}
	if got := service.Sync(target); got.Err != nil {
		t.Fatal(got.Err)
	}
	saved := string(space.journal)
	space.MapFS["study/space.json"].Data = []byte(`{"templates":[],"files":{"a":"new","guide":"second"}}`)
	service.Files = editingSpace{space}
	got := service.Sync(target)
	if got.Err == nil || !strings.Contains(got.Err.Error(), "file changed") || !got.Changed || len(got.Items) != 1 {
		t.Fatalf("expected partial sync, got %+v", got)
	}
	if string(space.MapFS["study/guide"].Data) != "local" || string(space.journal) != saved {
		t.Fatal("sync overwrote a local edit or claimed ownership of it")
	}
}

type editingSpace struct{ *memorySpace }

func (m editingSpace) CreateFile(p string, data []byte) error {
	m.MapFS["study/guide"].Data = []byte("local")
	return m.memorySpace.CreateFile(p, data)
}
