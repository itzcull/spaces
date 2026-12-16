package tests_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const workLayout = `{
  "version":1,"name":"study","root":"root","types":{
    "root":{"kind":"folder","requires":{"work":"work"}},
    "work":{"kind":"folder"}
  }
}`

func journalPath(t *testing.T) string {
	t.Helper()
	records, err := filepath.Glob(filepath.Join(os.Getenv("XDG_STATE_HOME"), "spaces", "*.json"))
	must(t, err)
	if len(records) != 1 {
		t.Fatalf("expected one journal: %v", records)
	}
	return records[0]
}

func TestSharedFoldersRespectUmaskButTheJournalStaysPrivate(t *testing.T) {
	s := start(t)
	original := unix.Umask(0002)
	defer unix.Umask(original)
	write(t, "input", workLayout)
	s.run(0, "init", "team/project", "--config", "input")
	write(t, "team/project/work/guide", "keep")
	write(t, "team/project/spaces.json", `{"version":1,"name":"study","root":"root","types":{
 "root":{"kind":"folder","requires":{"archive":"archive"}},
 "archive":{"kind":"folder","requires":{"notes":"work"}},
 "work":{"kind":"folder"}}}`)
	s.run(0, "migration", "generate", "Archive", "--move", "work=archive/notes", "--config", "team/project/spaces.json")
	s.run(0, "migrate", "team/project")
	for _, path := range []string{"team", "team/project", "team/project/archive", "team/project/archive/notes"} {
		info, err := os.Stat(path)
		must(t, err)
		if info.Mode().Perm() != 0775 {
			t.Fatalf("%s: got %v, want 0775", path, info.Mode())
		}
	}
	info, err := os.Stat("state/spaces")
	must(t, err)
	if info.Mode().Perm() != 0700 {
		t.Fatalf("journal directory: %v, want 0700", info.Mode())
	}
}

func migratedCheckout(t *testing.T) session {
	t.Helper()
	s := start(t)
	write(t, "input", workLayout)
	must(t, os.Mkdir("study", 0755))
	s.run(0, "adopt", "study", "--config", "input")
	s.run(0, "sync", "study")
	write(t, "study/work/guide", "keep")
	write(t, "study/spaces.json", strings.Replace(workLayout, `"work":"work"`, `"new":"work"`, 1))
	s.run(0, "migration", "generate", "Move", "--move", "work=new", "--config", "study/spaces.json")
	s.run(0, "migrate", "study")
	return s
}

func TestOnlyTheOriginalCheckoutCanRollBackAtTheSamePath(t *testing.T) {
	s := migratedCheckout(t)
	must(t, os.Rename("study", "previous"))
	must(t, os.CopyFS("study", os.DirFS("previous")))
	s.run(2, "rollback", "study")
	absent(t, "study/work")
	if read(t, "study/new/guide") != "keep" {
		t.Fatal("changed the replacement checkout")
	}
	must(t, os.Rename("study", "replacement"))
	must(t, os.Rename("previous", "study"))
	s.run(0, "rollback", "study")
	if read(t, "study/work/guide") != "keep" {
		t.Fatal("failed to restore the original")
	}
	path := journalPath(t)
	write(t, path, "null")
	contains(t, s.run(2, "sync", "study").err, "invalid state: "+path)
	if read(t, path) != "null" || read(t, "study/work/guide") != "keep" {
		t.Fatal("sync modified invalid state or user content")
	}
}

func TestMissingOrMismatchedJournalBlocksOnlyTheAffectedCheckout(t *testing.T) {
	s := migratedCheckout(t)
	path := journalPath(t)
	must(t, os.Rename(path, "prior-device.json"))
	contains(t, s.run(2, "sync", "study").err, "checkout identity")
	must(t, os.Rename("prior-device.json", path))
	s.run(0, "check", "study")
	var record map[string]any
	must(t, json.Unmarshal([]byte(read(t, path)), &record))
	record["birthTime"] = "prior-checkout"
	data, err := json.Marshal(record)
	must(t, err)
	write(t, path, string(data))
	contains(t, s.run(2, "check", "study").err, "checkout identity")
	must(t, os.CopyFS("replacement", os.DirFS("study")))
	s.run(0, "check", "replacement")
}

func TestLaterMovesFromAnotherCheckoutNeverBecomeLocalUndoPoints(t *testing.T) {
	for _, action := range []string{"sync", "migrate", "rollback"} {
		t.Run(action, func(t *testing.T) {
			s := start(t)
			write(t, "input", originalLayout)
			s.run(0, "init", "docs", "--config", "input")
			t.Chdir("docs")
			one := strings.Replace(originalLayout, `"old":"notes"`, `"one":"notes"`, 1)
			write(t, "spaces.json", one)
			s.applyMove("First", "old=one")
			must(t, os.Rename("one", "old"))
			s.run(2, "check")
			must(t, os.Rename("old", "one"))
			write(t, "spaces.json", strings.Replace(one, `"work":"work"`, `"two":"work"`, 1))
			s.run(0, "migration", "generate", "Second", "--move", "work=two")
			must(t, os.Rename("work", "two"))
			if action != "rollback" {
				s.run(0, action)
			}
			s.run(2, "rollback")
			folders(t, "one", "two")
			absent(t, "old", "work")
		})
	}
}

func TestNewerDeclarationsBlockRollbackOfAnInterruptedVersion(t *testing.T) {
	s := start(t)
	write(t, "input", originalLayout)
	s.run(0, "init", "docs", "--config", "input")
	t.Chdir("docs")
	write(t, "old/a.md", "keep")
	write(t, "spaces.json", movedLayout)
	s.applyMove("First", "old=new/notes")
	write(t, "spaces.json", strings.Replace(movedLayout, `"work":"work"`, `"two":"work"`, 1))
	s.run(0, "migration", "generate", "Second", "--move", "work=two")
	path := journalPath(t)
	var record map[string]json.RawMessage
	must(t, json.Unmarshal([]byte(read(t, path)), &record))
	var history []map[string]any
	must(t, json.Unmarshal(record["history"], &history))
	history[0]["incomplete"] = true
	updated, err := json.Marshal(history)
	must(t, err)
	record["history"] = updated
	data, err := json.Marshal(record)
	must(t, err)
	write(t, path, string(data))
	items := s.json(0, "migration", "list").Items
	if len(items) != 2 || items[0]["status"] != "interrupted" || items[0]["rollback"] != false || items[0]["rollbackReason"] != "interrupted version has newer declarations" {
		t.Fatalf("unsafe rollback status: %+v", items)
	}
	if got := s.json(2, "rollback"); got.ErrorCode != "rollback_blocked" {
		t.Fatalf("rollback: %+v", got)
	}
	absent(t, "old")
	folders(t, "work")
	if read(t, "new/notes/a.md") != "keep" {
		t.Fatal("lost migrated file")
	}
}

func TestChangedHistoryCannotRedirectMovesOrAuthorizeRollback(t *testing.T) {
	s := start(t)
	write(t, "input", workLayout)
	s.run(0, "init", "study", "--config", "input")
	write(t, "study/work/one", "private")
	write(t, "study/spaces.json", strings.Replace(workLayout, `"work":"work"`, `"choices":"work"`, 1))
	s.run(0, "migration", "generate", "Moved", "--move", "work=choices", "--config", "study/spaces.json")
	const version = "study/.spaces/migrations/001-moved.json"
	original := read(t, version)
	write(t, version, strings.ReplaceAll(original, `"choices"`, `"wrong"`))
	s.run(2, "migration", "apply", "study")
	absent(t, "study/wrong")
	if read(t, "study/work/one") != "private" {
		t.Fatal("changed original file")
	}
	write(t, version, original)
	must(t, os.CopyFS("fresh/.spaces", os.DirFS("study/.spaces")))
	write(t, "fresh/spaces.json", read(t, "study/spaces.json"))
	s.run(0, "sync", "--fresh", "fresh")
	folders(t, "fresh/choices")
	absent(t, "fresh/work")
	s.run(2, "rollback", "fresh")
	s.run(0, "migration", "apply", "study")
	write(t, version, strings.Replace(original, `"Moved"`, `"MOVED"`, 1))
	s.run(2, "rollback", "study")
	if read(t, "study/choices/one") != "private" {
		t.Fatal("changed migrated file")
	}
}
