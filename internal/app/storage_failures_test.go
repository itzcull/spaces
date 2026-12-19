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

type restrictedFiles struct {
	app.Files
	lookup, checked, read, list, mkdir, create, replace string
}

func (f restrictedFiles) Lookup(p string) (fs.FileInfo, error) {
	if p == f.lookup {
		return nil, fs.ErrPermission
	}
	return f.Files.Lookup(p)
}
func (f restrictedFiles) Checked(root, p string) (fs.FileInfo, error) {
	if path.Join(root, p) == f.checked {
		return nil, fs.ErrPermission
	}
	return f.Files.Checked(root, p)
}
func (f restrictedFiles) ReadFile(p string) ([]byte, error) {
	if p == f.read {
		return nil, fs.ErrPermission
	}
	return f.Files.ReadFile(p)
}
func (f restrictedFiles) ReadDir(p string) ([]fs.DirEntry, error) {
	if p == f.list {
		return nil, fs.ErrPermission
	}
	return f.Files.ReadDir(p)
}
func (f restrictedFiles) EnsureDir(p string) error {
	if p == f.mkdir {
		return fs.ErrPermission
	}
	return f.Files.EnsureDir(p)
}
func (f restrictedFiles) CreateFile(p string, b []byte) error {
	if p == f.create {
		return fs.ErrPermission
	}
	return f.Files.CreateFile(p, b)
}
func (f restrictedFiles) Replace(p string, b []byte, mode fs.FileMode) error {
	if p == f.replace {
		return fs.ErrPermission
	}
	return f.Files.Replace(p, b, mode)
}

func TestInaccessibleInputsStopWrites(t *testing.T) {
	const declaration = "study/spaces.json"
	const snapshot = "study/.spaces/snapshot.json"
	const versions = "study/.spaces/migrations"
	for _, tc := range []struct {
		name, command string
		deny          restrictedFiles
	}{
		{"root search", "current", restrictedFiles{lookup: declaration}},
		{"find declaration", "sync", restrictedFiles{lookup: declaration}},
		{"load declaration", "sync", restrictedFiles{read: declaration}},
		{"list migrations", "sync", restrictedFiles{list: versions}},
		{"read migration", "sync", restrictedFiles{read: versions + "/001-move.json"}},
		{"read snapshot", "migration generate", restrictedFiles{read: snapshot}},
		{"create required folder", "sync", restrictedFiles{mkdir: "study/guide"}},
		{"create root declaration", "init", restrictedFiles{create: "new/spaces.json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := study()
			root := "study"
			if tc.command == "init" {
				root = "new"
			}
			if tc.deny.list == versions || strings.HasPrefix(tc.deny.read, versions+"/") {
				m.MapFS[versions+"/001-move.json"] = &fstest.MapFile{Data: []byte("{}")}
			}
			if tc.deny.read == snapshot {
				m.MapFS[snapshot] = m.MapFS[declaration]
			}
			svc := m.service()
			tc.deny.Files = m
			svc.Files = tc.deny
			result := svc.Run(app.Request{Command: tc.command, Target: app.Target{Path: root}})
			if !errors.Is(result.Err, fs.ErrPermission) || result.Changed || m.journal != nil || m.MapFS["study/guide"] != nil || m.MapFS["new/spaces.json"] != nil {
				t.Fatalf("expected a blocked operation: %+v", result)
			}
		})
	}
}

func TestInitReportsAnIncompleteBaseline(t *testing.T) {
	m := study()
	svc := m.service()
	svc.Files = restrictedFiles{Files: m, mkdir: "new/.spaces"}
	result := svc.Run(app.Request{Command: "init", Target: app.Target{Path: "new"}})
	if !errors.Is(result.Err, fs.ErrPermission) || !result.Changed || m.MapFS["new/spaces.json"] == nil || m.MapFS["new/.spaces/snapshot.json"] != nil {
		t.Fatalf("expected only the declaration: %+v", result)
	}
	if err := m.EnsureDir("study/guide"); err != nil {
		t.Fatal(err)
	}
	result = svc.Run(app.Request{Command: "init", Target: app.Target{Path: "study/guide"}})
	if !errors.Is(result.Err, fs.ErrExist) {
		t.Fatalf("existing directory: %+v", result)
	}
}

func TestNoteCreationRequiresAReadableTemplateAndSafeDestination(t *testing.T) {
	for _, deny := range []restrictedFiles{
		{read: "writing/templates/start.md"},
		{list: "writing/Notes"},
		{checked: "writing/Notes/11-new-note.md"},
	} {
		svc := writingSpace()
		deny.Files = svc.Files
		svc.Files = deny
		result := svc.Run(newNote("series", "Notes"))
		if !errors.Is(result.Err, fs.ErrPermission) || result.Changed {
			t.Fatalf("expected no note: %+v", result)
		}
	}
}

type failedLock struct{ acquire, release error }

func (l failedLock) Lock(string) (func() error, error) {
	if l.acquire != nil {
		return nil, l.acquire
	}
	return func() error { return l.release }, nil
}

func TestSyncDistinguishesLockFailureBeforeAndAfterWriting(t *testing.T) {
	for _, lock := range []failedLock{{acquire: fs.ErrPermission}, {release: fs.ErrPermission}} {
		m := study()
		svc := m.service()
		svc.Locks = lock
		result := svc.Sync(app.Target{Path: "study"})
		wrote := lock.release != nil
		if !errors.Is(result.Err, fs.ErrPermission) || result.Changed != wrote || (m.MapFS["study/guide"] != nil) != wrote {
			t.Fatalf("lock failure: %+v", result)
		}
	}
}

func TestAnUnreadableBundleStopsAnOfflineCheck(t *testing.T) {
	m := study()
	svc := m.service()
	m.MapFS["study/.spaces/types/books.json"] = &fstest.MapFile{}
	m.MapFS["study/spaces.json"].Data = []byte(`{"version":1,"name":"study","root":"home","types":{"home":{"kind":"folder"}},
 "imports":{"books":{"types":["pages"],"release":"1.0.0","sha256":"` + strings.Repeat("0", 64) + `"}}}`)
	svc.Files = restrictedFiles{Files: m, read: "study/.spaces/types/books.json"}
	result := svc.Check(app.Target{Path: "study"})
	if !errors.Is(result.Err, fs.ErrPermission) || app.FailureCodeOf(result.Err) != app.InvalidImport {
		t.Fatalf("expected inaccessible import: %+v", result)
	}
}

func TestRequiredFileCheckCannotPassWhenListingIsDenied(t *testing.T) {
	m := study()
	svc := m.service()
	svc.Files = restrictedFiles{Files: m, list: "study"}
	svc.Registry = func(p string) ([]byte, error) {
		if p == "registry/registry.json" {
			return []byte(`{"version":1,"spaces":["lab"],"types":{},"requiredFiles":{"lab":{"tree":"README"}}}`), nil
		}
		return []byte(emptySpace), nil
	}
	result := svc.Run(app.Request{Command: "check", Definition: "lab", Target: app.Target{Path: "study"}})
	if !errors.Is(result.Err, fs.ErrPermission) {
		t.Fatalf("expected unreadable folder: %+v", result)
	}
}

func TestAddPreservesLocalRulesWhenInstallationStops(t *testing.T) {
	const bundle = "study/.spaces/types/registry.json"
	const declaration = "study/spaces.json"
	for _, tc := range []struct {
		name    string
		deny    restrictedFiles
		partial bool
	}{
		{"no directory", restrictedFiles{mkdir: "study/.spaces/types"}, false},
		{"no bundle", restrictedFiles{create: bundle}, false},
		{"declaration gone", restrictedFiles{lookup: declaration}, true},
		{"declaration unreadable", restrictedFiles{read: declaration}, true},
		{"declaration read only", restrictedFiles{replace: declaration}, true},
		{"concurrent edit", restrictedFiles{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := study()
			svc := m.service()
			files := restrictedFiles{Files: m}
			svc.Files = &files
			want := string(m.MapFS[declaration].Data)
			svc.Registry = func(p string) ([]byte, error) {
				if p == "registry/registry.json" {
					return []byte(`{"version":1,"spaces":[],"types":{"pages":"1.0.0"}}`), nil
				}
				tc.deny.Files = m
				files = tc.deny
				if tc.name == "concurrent edit" {
					want = emptySpace
					m.MapFS[declaration].Data = []byte(want)
				}
				return []byte(`{"version":1,"release":"1.0.0","types":{"pages":{"kind":"folder"}}}`), nil
			}
			result := svc.Run(app.Request{Command: "add", Target: app.Target{Path: "study"}, Argument: "pages"})
			if result.Err == nil || result.Changed != tc.partial || (m.MapFS[bundle] != nil) != tc.partial || string(m.MapFS[declaration].Data) != want {
				t.Fatalf("unsafe installation: %+v", result)
			}
		})
	}
}
