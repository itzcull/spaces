package app

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func rename(resource, from, to string) transition {
	return transition{Version: 1, Name: "Rename", Before: map[string]string{resource: from}, After: map[string]string{resource: to}, Operations: []operation{{Type: "move", Resource: resource, From: from, To: to}}}
}

func TestReviewedMovesCannotOrphanOrMergeFolders(t *testing.T) {
	for _, tc := range []struct{ before, after, reason string }{
		{"old/child", "elsewhere", "preserve nested folder"},
		{"other", "new/child", "overlapping move destinations"},
		{"other", "old/child", "overlapping move:"},
	} {
		change := rename("work", "old", "new")
		change.Before["notes"] = tc.before
		change.After["notes"] = tc.after
		if err := change.validate(nil); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%s -> %s: %v", tc.before, tc.after, err)
		}
	}
	change := rename("work", "old", "new")
	if err := change.validate(map[string]string{"work": "elsewhere"}); err == nil {
		t.Fatal("accepted a source that disagrees with the previous version")
	}
	change.Name = " "
	if err := change.validate(nil); err == nil {
		t.Fatal("accepted a migration with no usable name")
	}
}

func TestHistoryMustIdentifyASingleVersionAndOwner(t *testing.T) {
	first := rename("work", "a", "b")
	for _, tc := range []struct {
		next   transition
		reason string
	}{
		{rename("work", "b", "a"), "repeats"},
		{rename("other", "b", "c"), "ambiguous ownership"},
		{rename("work", "c", "d"), "discontinuous"},
	} {
		var m manifest
		m.addTransition(first)
		m.addTransition(tc.next)
		_, err := new(state).pendingVersions(recoveryStore{}, ".", m)
		if err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("expected %s: %v", tc.reason, err)
		}
	}
	_, err := matchingVersion([]transition{first, rename("work", "b", "a")}, map[string]string{"work": "a"}, map[string]string{"work": "a"}, 0, false)
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("cannot infer which visit to a: %v", err)
	}
}

type recoveryStore struct {
	LayoutStore
	dirs                map[string]bool
	denied              string
	unreadable, blocked bool
}

func (s recoveryStore) Checked(_, p string) (fs.FileInfo, error) {
	if p == s.denied {
		return nil, fs.ErrPermission
	}
	if !s.dirs[p] {
		return nil, nil
	}
	return fstest.MapFS{p: {Mode: fs.ModeDir}}.Stat(p)
}
func (s recoveryStore) Fingerprint(p string) (string, error) {
	if s.unreadable {
		return "", fs.ErrPermission
	}
	if !s.dirs[p] {
		return "", fs.ErrNotExist
	}
	return "contents", nil
}
func (s recoveryStore) Move(_, from, to string) error {
	if s.blocked {
		return fs.ErrPermission
	}
	delete(s.dirs, from)
	s.dirs[to] = true
	return nil
}

func TestFailedMigrationReportsMovesAndLeavesARecoverableJournal(t *testing.T) {
	steps := [][]move{{{From: "old", To: "new"}}}
	for _, tc := range []struct {
		name       string
		store      recoveryStore
		failSaveAt string
	}{
		{"lost access", recoveryStore{denied: "old"}, ""},
		{"unreadable content", recoveryStore{unreadable: true}, ""},
		{"cannot record intent", recoveryStore{}, "old"},
		{"cannot record completion", recoveryStore{}, "new"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := tc.store
			store.dirs = map[string]bool{"old": true}
			var saved []byte
			s := state{journal: Journal{Save: func(data []byte, empty bool) error {
				if store.dirs[tc.failSaveAt] {
					return fs.ErrPermission
				}
				saved = data
				return nil
			}}}
			done, err := s.migrate(store, ".", steps)
			if !errors.Is(err, fs.ErrPermission) {
				t.Fatalf("expected storage failure: %v", err)
			}
			if tc.failSaveAt == "new" {
				if len(done) != 1 || done[0] != "new" || !store.dirs["new"] || !strings.Contains(string(saved), `"incomplete":true`) {
					t.Fatalf("missing recovery record: %s %v", saved, done)
				}
			} else if len(done) != 0 || !store.dirs["old"] || saved != nil {
				t.Fatal("modified the checkout before securing recovery")
			}
		})
	}
}

func TestInterruptedRollbackRequiresVerifiableHistoryAndSafeEndpoints(t *testing.T) {
	var m manifest
	m.addTransition(rename("work", "old", "new"))
	for _, tc := range []struct {
		name, denied                                   string
		both, extraHash, changed, saveFailure, blocked bool
	}{
		{name: "source unavailable", denied: "old"},
		{name: "destination unavailable", denied: "new"},
		{name: "both paths occupied", both: true},
		{name: "extra fingerprint", extraHash: true},
		{name: "edited move", changed: true},
		{name: "journal read only", saveFailure: true},
		{name: "rename denied", blocked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := entry{Moves: m.Migrations[0], Incomplete: true, Before: []string{"contents"}}
			if tc.extraHash {
				record.Before = append(record.Before, "unexpected")
			}
			if tc.changed {
				record.Moves = []move{{From: "other", To: "new"}}
			}
			s := state{History: []entry{record}, journal: Journal{Save: func([]byte, bool) error {
				if tc.saveFailure {
					return fs.ErrPermission
				}
				return nil
			}}}
			store := recoveryStore{dirs: map[string]bool{"old": tc.both, "new": true}, denied: tc.denied, blocked: tc.blocked}
			result, err := s.rollback(store, ".", m)
			if err == nil || len(result.Restored) != 0 || !store.dirs["new"] || len(s.History) != 1 {
				t.Fatalf("lost recovery state: %+v %v", result, err)
			}
			if tc.blocked || tc.saveFailure || tc.denied != "" {
				if !errors.Is(err, fs.ErrPermission) {
					t.Fatalf("lost cause: %v", err)
				}
			}
		})
	}
}
