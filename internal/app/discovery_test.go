package app_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/itzcull/spaces/internal/app"
)

type inaccessibleLocation struct{ app.Locations }

func (inaccessibleLocation) Absolute(string) (string, error) { return "", fs.ErrPermission }

type unreadableIdentity struct{ app.Locations }

func (unreadableIdentity) Stat(string) (fs.FileInfo, error) { return nil, fs.ErrPermission }

type interruptedWalk struct{ app.LayoutStore }

func (w interruptedWalk) Walk(root string, visit fs.WalkDirFunc) error {
	return visit(root, nil, fs.ErrPermission)
}

func TestRecursiveSyncStopsAtAnInaccessibleBoundary(t *testing.T) {
	for _, problem := range []string{"root", "identity", "walk", "nested declaration"} {
		svc := treeService(map[string]string{"lab/spaces.json": emptySpace, "lab/child/spaces.json": emptySpace})
		switch problem {
		case "root":
			svc.Locations = inaccessibleLocation{svc.Locations}
		case "identity":
			svc.Locations = unreadableIdentity{svc.Locations}
		case "walk":
			svc.Layouts = interruptedWalk{svc.Layouts}
		case "nested declaration":
			svc.Files = restrictedFiles{Files: svc.Files, lookup: "lab/child/spaces.json"}
		}
		result := svc.Sync(app.Target{Path: "lab", Recursive: true})
		if !errors.Is(result.Err, fs.ErrPermission) || result.Changed {
			t.Fatalf("%s: %+v", problem, result)
		}
	}
}

func TestRecursiveSyncRejectsRepeatedPathsAndSharedDirectories(t *testing.T) {
	for _, tc := range []struct{ second, reason string }{
		{"BOOK", "repeated space"}, {"alias", "repeated physical space"},
	} {
		svc := treeService(map[string]string{"lab/spaces.json": emptySpace, "lab/book/spaces.json": emptySpace, "lab/" + tc.second + "/spaces.json": emptySpace})
		m := svc.Files.(*memorySpace)
		m.MapFS["lab/"+tc.second].Sys = m.MapFS["lab/book"].Sys
		result := svc.Sync(app.Target{Path: "lab", Recursive: true})
		if result.Err == nil || !strings.Contains(result.Err.Error(), tc.reason) || result.Changed || result.Phase != "discovery" {
			t.Fatalf("expected %s: %+v", tc.reason, result)
		}
	}
}

type missingInfo struct{ fs.DirEntry }

func (missingInfo) Info() (fs.FileInfo, error) { return nil, fs.ErrPermission }

type unreadableEntries struct{ app.LayoutStore }

func (w unreadableEntries) Walk(root string, visit fs.WalkDirFunc) error {
	return w.LayoutStore.Walk(root, func(p string, e fs.DirEntry, err error) error { return visit(p, missingInfo{e}, err) })
}

type foldedGuide struct{ *memorySpace }

func (m foldedGuide) Lookup(p string) (fs.FileInfo, error) {
	if p == "study/guide" {
		p = "study/Guide"
	}
	return m.memorySpace.Lookup(p)
}
func (m foldedGuide) Checked(root, rel string) (fs.FileInfo, error) {
	if rel == "guide" {
		rel = "Guide"
	}
	return m.memorySpace.Checked(root, rel)
}

func TestCaseAliasOfTheSameDirectorySatisfiesTheRequiredFolder(t *testing.T) {
	m := study()
	m.MapFS["study/Guide"] = &fstest.MapFile{Mode: fs.ModeDir, Sys: "guide"}
	svc := m.service()
	svc.Files = foldedGuide{m}
	if got := svc.Check(app.Target{Path: "study"}); got.Err != nil || got.Drift {
		t.Fatalf("same physical folder: %+v", got)
	}
}

func TestCaseVariantsNeedPhysicalIdentityToSatisfyARequiredFolder(t *testing.T) {
	for _, problem := range []string{"distinct", "missing", "lookup denied", "entry denied"} {
		m := study()
		m.MapFS["study/Guide"] = &fstest.MapFile{Mode: fs.ModeDir, Sys: "upper"}
		if problem != "missing" {
			m.MapFS["study/guide"] = &fstest.MapFile{Mode: fs.ModeDir, Sys: "lower"}
		}
		svc := m.service()
		switch problem {
		case "lookup denied":
			svc.Files = restrictedFiles{Files: m, lookup: "study/guide"}
		case "entry denied":
			svc.Layouts = unreadableEntries{svc.Layouts}
		}
		result := svc.Check(app.Target{Path: "study"})
		if strings.HasSuffix(problem, "denied") {
			if !errors.Is(result.Err, fs.ErrPermission) {
				t.Fatalf("%s: %+v", problem, result)
			}
		} else if result.Err != nil || !result.Drift {
			t.Fatalf("accepted %s case variant: %+v", problem, result)
		}
	}
}

func TestSyncRechecksMissingFoldersAfterCreatingTheParent(t *testing.T) {
	for _, unavailable := range []bool{false, true} {
		m := study()
		m.MapFS["study/spaces.json"].Data = []byte(`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"work":"project"}},"project":{"kind":"folder","requires":{"notes":"notes"}},"notes":{"kind":"folder"}}}`)
		svc := m.service()
		svc.Files = &changingParent{memorySpace: m, unavailable: unavailable}
		result := svc.Sync(app.Target{Path: "study"})
		if unavailable {
			if !errors.Is(result.Err, fs.ErrPermission) || !result.Changed {
				t.Fatalf("continued into inaccessible parent: %+v", result)
			}
		} else if result.Err != nil || len(result.Items) != 1 || m.MapFS["study/work/notes"].Mode.Perm() != 0700 {
			t.Fatalf("replaced an existing folder: %+v", result)
		}
	}
}

type changingParent struct {
	*memorySpace
	unavailable bool
}

func (m *changingParent) EnsureDir(p string) error {
	m.MapFS[p+"/notes"] = &fstest.MapFile{Mode: fs.ModeDir | 0700}
	return m.memorySpace.EnsureDir(p)
}
func (m *changingParent) Checked(root, rel string) (fs.FileInfo, error) {
	if m.unavailable && rel == "work" && m.MapFS["study/work"] != nil {
		return nil, fs.ErrPermission
	}
	return m.memorySpace.Checked(root, rel)
}

func TestOversizedOptionalSubtreesStopChecksAndBaselineComparison(t *testing.T) {
	const large = `{"version":1,"name":"lab","root":"root","types":{"root":{"kind":"folder","accepts":["project"]},"project":{"kind":"folder","requires":{"notes":"notes"}},"notes":{"kind":"folder"}}}`
	for _, source := range []string{"declaration", "reviewed", "synced"} {
		m := study()
		m.MapFS["study/"+strings.Repeat("x", 4096)] = &fstest.MapFile{Mode: fs.ModeDir}
		m.MapFS["study/spaces.json"].Data = []byte(emptySpace)
		switch source {
		case "declaration":
			m.MapFS["study/spaces.json"].Data = []byte(large)
		case "reviewed":
			m.MapFS["study/.spaces/snapshot.json"] = &fstest.MapFile{Data: []byte(large)}
		case "synced":
			m.journal = []byte(`{"synced":` + large + `}`)
		}
		result := m.service().Check(app.Target{Path: "study"})
		if result.Err == nil || !strings.Contains(result.Err.Error(), "required structure too large") {
			t.Fatalf("%s: %+v", source, result)
		}
	}
}
