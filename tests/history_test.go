package tests_test

import (
	"os"
	"strings"
	"testing"
)

func TestMissingEndpointsCannotBeReportedAsPendingHistory(t *testing.T) {
	s := planMeetingsMove(t)
	must(t, os.Rename("meetings", "../saved"))
	contains(t, s.run(2, "migration", "list").err, "incomplete")
	absent(t, "context", "meetings")
}

func TestInvalidMigrationRecordsCannotAuthorizeAMove(t *testing.T) {
	s := start(t)
	write(t, "input", workLayout)
	s.run(0, "init", "study", "--config", "input")
	t.Chdir("study")
	write(t, "work/note", "preserve")
	write(t, "spaces.json", strings.Replace(workLayout, `"work":"work"`, `"notes":"work"`, 1))
	s.run(0, "migration", "generate", "Rename", "--move", "work=notes")

	const file = ".spaces/migrations/001-rename.json"
	const move = `{"type":"move","resource":"work","from":"work","to":"notes"}`
	const prefix = `{"version":1,"name":"Rename","before":{"work":"work"},"after":{"work":"notes"},"operations":[`
	for _, tc := range []struct{ name, record, reason string }{
		{"invalid JSON", "{", "001-rename.json"},
		{"wrong filename", strings.Replace(read(t, file), "Rename", "Archive", 1), "filename"},
		{"empty operations", prefix + `]}`, "no operations"},
		{"duplicate move", prefix + move + "," + move + `]}`, "invalid move"},
		{"wrong operation", prefix + strings.Replace(move, "move", "delete", 1) + `]}`, "invalid move"},
		{"wrong source", prefix + strings.Replace(move, `"from":"work"`, `"from":"other"`, 1) + `]}`, "invalid move"},
		{"wrong destination", prefix + strings.Replace(move, "notes", "other", 1) + `]}`, "invalid move"},
		{"unsafe identity", strings.ReplaceAll(prefix+move+`]}`, `"work":`, `"../work":`), "invalid migration layout"},
		{"reserved destination", strings.ReplaceAll(prefix+move+`]}`, "notes", ".git"), "invalid migration layout"},
		{"colliding destinations", strings.Replace(prefix+move+`]}`, `"work":"notes"`, `"work":"notes","other":"NOTES"`, 1), "invalid migration layout"},
		{"missing operation", strings.NewReplacer(`"work":"work"`, `"work":"work","other":"extra"`, `"work":"notes"`, `"work":"notes","other":"next"`).Replace(prefix + move + `]}`), "missing move"},
		{"move into self", strings.ReplaceAll(prefix+move+`]}`, "notes", "work/notes"), "overlapping move"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sub := s
			sub.t = t
			write(t, file, tc.record)
			result := sub.json(2, "migration", "apply")
			if result.ErrorCode != "migration_history" || result.Recovery != "review_history" {
				t.Fatalf("unsafe migration: %+v", result)
			}
			contains(t, result.Error, tc.reason)
			absent(t, "notes", "other")
			if read(t, "work/note") != "preserve" {
				t.Fatal("changed the source")
			}
		})
	}
	write(t, file, "{")
	contains(t, s.run(2, "doctor").out, "review rollback")
}

func TestMigrationHistoryRequiresAnUnbrokenSequenceAndMatchingSnapshot(t *testing.T) {
	s := planMeetingsMove(t)
	const first = ".spaces/migrations/001-move-notes.json"
	const second = ".spaces/migrations/002-move-notes.json"
	version := read(t, first)
	must(t, os.Remove(first))
	write(t, second, strings.Replace(version, `"version": 1`, `"version": 2`, 1))
	contains(t, s.run(2, "migration", "apply").err, "missing, duplicate or unfinished migration v1")
	must(t, os.Remove(second))
	must(t, os.Symlink("untrusted", first))
	contains(t, s.run(2, "migration", "apply").err, "unsafe migration")
	must(t, os.Remove(first))
	write(t, first, version)
	write(t, ".spaces/migrations/README.md", "instructions")
	s.run(0, "migration", "plan")
	const snapshot = ".spaces/snapshot.json"
	must(t, os.Remove(snapshot))
	contains(t, s.run(2, "migrate").err, "snapshot")
	write(t, snapshot, meetings)
	contains(t, s.run(2, "migrate").err, "snapshot")
	write(t, snapshot, "invalid")
	contains(t, s.run(2, "migrate").err, "snapshot")
	absent(t, "context")
	folders(t, "meetings")
}

func TestDraftHistoryShowsWhyTheLastAppliedVersionCannotBeUndone(t *testing.T) {
	s := planMeetingsMove(t)
	for _, version := range []string{"0", "2", "unknown"} {
		contains(t, s.run(2, "migration", "show", version).err, "unknown migration")
	}
	if list := s.json(0, "migration", "list").Items; len(list) != 1 || list[0]["status"] != "pending" || list[0]["version"] != float64(1) || list[0]["transition"] != nil {
		t.Fatalf("pending: %+v", list)
	}
	s.applyAndCheck()
	s.run(0, "migration", "create", "Review")
	list := s.json(0, "migration", "list").Items
	if len(list) != 2 || list[0]["rollback"] != false || list[0]["rollbackReason"] != "unfinished migration draft" || list[1]["status"] != "draft" || list[1]["version"] != float64(2) {
		t.Fatalf("draft: %+v", list)
	}
	contains(t, s.run(0, "migration", "list").out, "rollback=false: unfinished migration draft")
	shown := s.json(0, "migration", "show", "2").Items
	if len(shown) != 1 || shown[0]["transition"] == nil || shown[0]["name"] != "Review" {
		t.Fatalf("draft details: %+v", shown)
	}
	s.run(2, "rollback")
	folders(t, "context/meetings")
}

func TestIncompleteMoveMappingsNeverReplaceTheReviewedLayout(t *testing.T) {
	s := start(t)
	write(t, "input", contextualMeetings)
	s.run(0, "init", "study", "--config", "input")
	t.Chdir("study")
	const snapshot = ".spaces/snapshot.json"
	before := read(t, snapshot)
	write(t, "spaces.json", strings.NewReplacer(`"context":"section"`, `"current":"section"`, `"meetings":"collection"`, `"calls":"collection"`).Replace(contextualMeetings))
	for _, mapping := range []string{"context", "=current", "context=", "missing=current", "context=missing"} {
		result := s.run(2, "migration", "generate", "Move", "--move", mapping)
		contains(t, result.err, "expected --move FROM=TO")
		if read(t, snapshot) != before {
			t.Fatalf("%q changed snapshot", mapping)
		}
		absent(t, "current", ".spaces/migrations")
	}
	contains(t, s.run(2, "migration", "generate", "Move", "--move", "context=current").err, "must preserve nested folder")
	contains(t, s.run(2, "migration", "generate", "!!!", "--move", "context=current").err, "provide a migration name")
	absent(t, "current", ".spaces/migrations")
	if read(t, snapshot) != before {
		t.Fatal("failed generation changed the snapshot")
	}
}

func TestHistoryCannotBeRemovedAfterAMove(t *testing.T) {
	s := planMeetingsMove(t)
	s.applyAndCheck()
	must(t, os.Remove(".spaces/migrations/001-move-notes.json"))
	for _, args := range [][]string{{"check"}, {"migration", "list"}, {"migration", "generate", "Next"}, {"rollback"}} {
		got := s.json(2, args...)
		if got.ErrorCode != "migration_history" {
			t.Fatalf("%v: %+v", args, got)
		}
	}
	absent(t, "meetings")
	folders(t, "context/meetings")
}

func TestSnapshotAndPrivateBaselineProtectDifferentKindsOfLayoutChange(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", workLayout)
	t.Chdir("study")
	contains(t, s.run(2, "config", "diff").err, "baseline")
	contains(t, s.run(2, "migration", "generate", "First").err, "baseline")
	s.run(0, "sync")
	write(t, "spaces.json", strings.Replace(workLayout, `"work":"work"`, `"work":"work","archive":"work"`, 1))
	s.run(0, "sync")
	folders(t, "work", "archive")
	write(t, "spaces.json", strings.Replace(workLayout, `"work":"work"`, `"work":"work","notes":"work"`, 1))
	diff := s.json(0, "config", "diff")
	ambiguous := false
	for _, item := range diff.Items {
		if item["kind"] == "ambiguous" {
			ambiguous = true
		}
	}
	if !ambiguous {
		t.Fatalf("expected ambiguous layout change: %+v", diff)
	}
	s.run(2, "sync")
	absent(t, "notes")
	write(t, "spaces.json", workLayout)
	s.run(0, "sync")
	folders(t, "work", "archive")
}

const projectLayout = `{"version":1,"name":"study","root":"home","types":{
	"home":{"kind":"folder","accepts":["project"]},
	"project":{"kind":"folder","requires":{"Notes":"plain"}},
	"plain":{"kind":"folder"}}}`

func TestNewRequiredFoldersDoNotCountAsEarlierProjectInstances(t *testing.T) {
	s := start(t)
	write(t, "input", projectLayout)
	s.run(0, "init", "study", "--config", "input")
	s.run(0, "sync", "study")
	write(t, "study/spaces.json", strings.Replace(projectLayout, `"accepts"`, `"requires":{"Archive":"plain"},"accepts"`, 1))
	for _, item := range s.json(0, "config", "diff", "study").Items {
		if item["kind"] == "unmanage" || item["kind"] == "ambiguous" {
			t.Fatalf("a new folder cannot remove an earlier requirement: %+v", item)
		}
	}
	s.run(0, "sync", "study")
	folders(t, "study/Archive")
	updated := strings.Replace(read(t, "study/spaces.json"), `"Archive":"plain"`, `"Archive":"plain","Tasks":"plain"`, 1)
	write(t, "study/spaces.json", updated)
	s.run(0, "sync", "study")
	folders(t, "study/Tasks")
	absent(t, "study/Archive/Notes")
}

func TestRemovingAnAcceptedTypeStillShowsExistingProjectRequirements(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", projectLayout)
	must(t, os.Mkdir("study/design", 0755))
	s.run(0, "sync", "study")
	write(t, "study/spaces.json", strings.Replace(projectLayout, `"accepts":["project"]`, `"requires":{"Archive":"plain"}`, 1))
	contains(t, s.run(0, "config", "diff", "study").out, "unmanage design/Notes", "ambiguous")
	s.run(2, "sync", "study")
	folders(t, "study/design/Notes")
	absent(t, "study/Archive")
}

func TestReorderingRequiredFoldersDoesNotChangeTheConfiguration(t *testing.T) {
	s := start(t)
	const pair = `"Notes":"plain","Tasks":"plain"`
	input := strings.Replace(projectLayout, `"Notes":"plain"`, pair, 1)
	write(t, "input", input)
	s.run(0, "init", "study", "--config", "input")
	write(t, "study/spaces.json", strings.Replace(input, pair, `"Tasks":"plain","Notes":"plain"`, 1))
	if diff := s.json(0, "config", "diff", "study"); len(diff.Items) != 0 {
		t.Fatalf("equivalent requirements produced a diff: %+v", diff.Items)
	}
}

func TestAdoptProtectsExistingSnapshotsAndRefusesLinkedInputs(t *testing.T) {
	s := start(t)
	write(t, "input", study)
	must(t, os.Symlink("input", "linked"))
	for _, input := range []string{"linked", "missing"} {
		contains(t, s.run(2, "init", "project", "--config", input).err, "regular input")
		absent(t, "project")
	}
	s.run(2, "adopt", "missing")
	write(t, "study/.spaces/snapshot.json", "preserve")
	s.run(2, "adopt", "study")
	absent(t, "study/spaces.json")
	if read(t, "study/.spaces/snapshot.json") != "preserve" {
		t.Fatal("adopt replaced the existing snapshot")
	}
	must(t, os.Mkdir("unsafe", 0755))
	must(t, os.Symlink(s.base, "unsafe/.spaces"))
	s.run(2, "adopt", "unsafe")
	absent(t, "unsafe/spaces.json", "snapshot.json")
	write(t, "study/spaces.json", study)
	must(t, os.Remove("study/.spaces/snapshot.json"))
	must(t, os.Mkdir("study/.spaces/snapshot.json", 0755))
	contains(t, s.run(2, "sync", "study").err, "snapshot")
	absent(t, "study/Notes")
}
