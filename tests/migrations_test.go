package tests_test

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

const originalLayout = `{
  "version":1,"name":"study","root":"root","types":{
    "root":{"kind":"folder","requires":{"old":"notes","work":"work"}},
    "work":{"kind":"folder","accepts":[]},
    "notes":{"kind":"folder","accepts":["note","extra"]},
    "note":{"kind":"file","extensions":["md"],"name":"a"},
    "extra":{"kind":"folder","accepts":[]}
  }
}`

const movedLayout = `{
 "version":1,"name":"study","root":"root","types":{
 "root":{"kind":"folder","requires":{"new":"parent","work":"work"}},
 "parent":{"kind":"folder","requires":{"notes":"notes"}},
 "work":{"kind":"folder","accepts":[]},
 "notes":{"kind":"folder","accepts":["note","extra"]},
 "note":{"kind":"file","extensions":["md"],"name":"a"},
 "extra":{"kind":"folder","accepts":[]}
 }}`

func TestOnlyAnExplicitMigrationMovesFilesAndOnlyItsCheckoutCanUndoIt(t *testing.T) {
	s := start(t)
	write(t, "input", originalLayout)
	s.run(0, "init", "docs", "--config", "input")
	write(t, "docs/old/a.md", "keep")
	write(t, "docs/spaces.json", movedLayout)
	changes := s.json(0, "config", "diff", "docs").Items
	var removed, added bool
	for _, change := range changes {
		if change["kind"] == "unmanage" && change["before"] == "old" {
			removed = true
		}
		if change["kind"] == "add" && change["after"] == "new/notes" {
			added = true
		}
	}
	if !removed || !added {
		t.Fatalf("expected separate removal and addition: %+v", changes)
	}
	s.run(2, "sync", "docs")
	s.run(2, "migration", "generate", "Move", "--config", "docs/spaces.json")
	s.run(0, "migration", "generate", "Move", "--move", "old=new/notes", "--config", "docs/spaces.json")
	contains(t, s.run(0, "plan", "docs").out, "move v1 old -> new/notes")
	s.run(1, "check", "docs")
	s.run(2, "sync", "docs")
	absent(t, "docs/new", "state")
	if read(t, "docs/old/a.md") != "keep" {
		t.Fatal("preview changed the source")
	}
	s.run(0, "migrate", "docs")
	absent(t, "docs/old")
	if read(t, "docs/new/notes/a.md") != "keep" {
		t.Fatal("lost migrated content")
	}
	if got := s.run(0, "migrate", "docs").out; got != "" {
		t.Fatalf("repeat migration: %s", got)
	}
	s.run(0, "check", "docs")
	must(t, os.CopyFS("clone", os.DirFS("docs")))
	s.run(0, "check", "clone")
	external := s.json(0, "migration", "list", "clone").Items
	if len(external) != 1 || external[0]["status"] != "external" || external[0]["rollback"] != false {
		t.Fatalf("external migration: %+v", external)
	}
	s.run(2, "rollback", "clone")
	s.run(0, "rollback", "docs")
	if read(t, "docs/old/a.md") != "keep" || read(t, "clone/new/notes/a.md") != "keep" {
		t.Fatal("rollback changed the wrong checkout")
	}
	s.run(1, "check", "docs")
}

func TestMovesRefuseLinksOccupiedDestinationsAndNestedSpaces(t *testing.T) {
	s := start(t)
	write(t, "input", originalLayout)
	s.run(0, "init", "docs", "--config", "input")
	t.Chdir("docs")
	write(t, "spaces.json", movedLayout)
	s.run(0, "migration", "generate", "Move", "--move", "old=new/notes")
	must(t, os.Symlink(s.base, "old/link"))
	s.run(2, "plan")
	must(t, os.Remove("old/link"))
	must(t, os.MkdirAll("new/notes", 0755))
	s.run(2, "plan")
	must(t, os.Remove("new/notes"))
	must(t, os.Remove("new"))
	write(t, "old/child/spaces.json", "invalid")
	s.run(2, "migrate")
	absent(t, "new")
	if read(t, "old/child/spaces.json") != "invalid" {
		t.Fatal("changed nested declaration")
	}
	must(t, os.Remove("old/child/spaces.json"))
	must(t, os.Mkdir("old/.spaces", 0755))
	s.run(2, "migrate")
	must(t, os.Remove("old/.spaces"))
	s.run(0, "migrate")
	write(t, "new/notes/child/spaces.json", "invalid")
	s.run(2, "rollback")
	must(t, os.Remove("new/notes/child/spaces.json"))
	must(t, os.Remove("new/notes/child"))
	write(t, "new/notes/child", "[]")
	s.run(2, "rollback")
	absent(t, "old")
	must(t, os.Remove("new/notes/child"))
	must(t, os.Mkdir("new/notes/child", 0755))
	s.run(0, "rollback")
	folders(t, "old/child")
}

type blockedDestination struct {
	app.LayoutStore
	path string
}

func (store blockedDestination) Move(root, from, to string) error {
	if to == store.path {
		return fs.ErrPermission
	}
	return store.LayoutStore.Move(root, from, to)
}

func TestAnInterruptedMigrationReportsCompletedMovesAndRestoresOnlyThose(t *testing.T) {
	s := start(t)
	write(t, "input", originalLayout)
	s.run(0, "init", "docs", "--config", "input")
	t.Chdir("docs")
	write(t, "old/a.md", "keep")
	write(t, "work/b", "next")
	must(t, os.Mkdir("locked", 0755))
	write(t, "spaces.json", strings.Replace(movedLayout, `"work":"work"}},`, `"locked":"locked"}},
 "locked":{"kind":"folder","requires":{"work":"work"}},`, 1))
	s.run(0, "migration", "generate", "Both", "--move", "old=new/notes", "--move", "work=locked/work")
	local := s.service.Layouts
	s.service.Layouts = blockedDestination{local, "locked/work"}
	result := s.json(2, "migrate")
	if result.Outcome != "partial" || result.Recovery != "review_history" {
		t.Fatalf("partial move: %+v", result)
	}
	equalJSON(t, string(result.Data), `{"completed":["new/notes"]}`)
	s.service.Layouts = local
	s.run(2, "sync")
	s.run(0, "rollback")
	if read(t, "old/a.md") != "keep" || read(t, "work/b") != "next" {
		t.Fatal("partial recovery lost content")
	}
	absent(t, "new/notes", "locked/work")
}

func (s session) applyMove(name string, moves ...string) {
	s.t.Helper()
	result := s.service.Run(app.Request{Command: "migration generate", Argument: name, Moves: moves})
	if result.Err != nil || !result.Changed {
		s.t.Fatalf("generate %s: %+v", name, result)
	}
	s.applyAndCheck()
}

func (s session) applyAndCheck() {
	s.t.Helper()
	applied := s.service.Run(app.Request{Command: "migrate"})
	if applied.Err != nil {
		s.t.Fatalf("apply: %+v", applied)
	}
	if got := s.service.Check(app.Target{}); got.Err != nil || got.Drift {
		s.t.Fatalf("after migration: %+v", got)
	}
}

func TestHandwrittenLayoutsPreserveNestedFoldersAcrossMovesAndRollbacks(t *testing.T) {
	s := start(t)
	const nested = `{
  "version":1,"name":"nested","root":"root","types":{
    "root":{"kind":"folder","requires":{"work":"work"}},
    "work":{"kind":"folder","requires":{"notes":"notes"}},
    "notes":{"kind":"folder","accepts":["note"]},
    "note":{"kind":"file","extensions":["md"],"name":"one"}
  }
}`
	write(t, "study/spaces.json", nested)
	t.Chdir("study")
	if got := s.service.Sync(app.Target{}); got.Err != nil {
		t.Fatal(got.Err)
	}
	write(t, "work/notes/one.md", "keep")
	renamed := strings.Replace(nested, `"notes":"notes"`, `"docs":"notes"`, 1)
	write(t, "spaces.json", renamed)
	if got := s.service.Sync(app.Target{}); got.Err == nil || got.Changed {
		t.Fatalf("unreviewed rename: %+v", got)
	}
	absent(t, "work/docs", ".spaces")
	s.applyMove("Rename", "work/notes=work/docs")
	s.run(0, "rollback")
	if read(t, "work/notes/one.md") != "keep" {
		t.Fatal("rollback lost the note")
	}
	s.applyAndCheck()
	write(t, "spaces.json", strings.Replace(renamed, `"work":"work"`, `"current":"work"`, 1))
	s.run(0, "migration", "generate", "Organize", "--move", "work=current")
	plan := s.json(0, "migration", "plan")
	if len(plan.Items) != 1 || plan.Items[0]["from"] != "work" || plan.Items[0]["to"] != "current" {
		t.Fatalf("expected one parent move: %+v", plan)
	}
	s.run(2, "sync")
	s.applyAndCheck()
	for _, path := range []string{"work/docs/one.md", "work/notes/one.md"} {
		if got := s.service.Run(app.Request{Command: "rollback"}); got.Err != nil || !got.Changed {
			t.Fatalf("rollback: %+v", got)
		}
		if read(t, path) != "keep" {
			t.Fatalf("did not restore %s", path)
		}
	}
}

func TestSharedFolderChangesNeedOneMovePerExistingInstance(t *testing.T) {
	s := start(t)
	const domains = `{
  "version":1,"name":"domains","root":"root","types":{
    "root":{"kind":"folder","accepts":["domain"]},
    "domain":{"kind":"folder","requires":{"notes":"collection"}},
    "collection":{"kind":"folder"}
  }
}`
	write(t, "lab/spaces.json", domains)
	t.Chdir("lab")
	must(t, os.Mkdir("design", 0755))
	must(t, os.Mkdir("research", 0755))
	s.run(0, "sync")
	write(t, "design/notes/a", "design")
	write(t, "research/notes/b", "research")
	write(t, "spaces.json", strings.Replace(domains, `"notes":"collection"`, `"docs":"collection"`, 1))
	s.run(2, "sync")
	s.run(2, "migration", "generate", "Rename", "--move", "design/notes=design/docs")
	absent(t, "design/docs", "research/docs")
	s.run(0, "migration", "generate", "Rename", "--move", "design/notes=design/docs", "--move", "research/notes=research/docs")
	s.applyAndCheck()
	if read(t, "design/docs/a") != "design" || read(t, "research/docs/b") != "research" {
		t.Fatal("incorrect instance moved")
	}
	must(t, os.Mkdir("product", 0755))
	s.run(0, "sync")
	folders(t, "product/docs")
	s.run(0, "check")
	s.run(0, "rollback")
	if read(t, "design/notes/a") != "design" || read(t, "research/notes/b") != "research" {
		t.Fatal("incorrect instance restored")
	}
}

func TestFreshSyncCannotReplaceMissingContentInAnEstablishedCheckout(t *testing.T) {
	s := planMeetingsMove(t)
	must(t, os.Rename("meetings", "../saved"))
	journal, err := s.service.Journals.Open(s.base + "/study")
	must(t, err)
	contains(t, s.run(2, "sync", "--fresh").err, "existing journal")
	absent(t, "context", "meetings")
	if read(t, journal.Path) != string(journal.Data) {
		t.Fatal("fresh sync changed migration history")
	}
	must(t, os.Rename("../saved", "meetings"))
	s.applyAndCheck()
}

func TestMigrationReportsOnlyMovesMadeByThisRun(t *testing.T) {
	s := planMeetingsMove(t)
	for _, want := range []bool{true, false} {
		result := s.service.Run(app.Request{Command: "migrate"})
		must(t, result.Err)
		if result.Changed != want {
			t.Fatalf("migration reported Changed=%t, want %t", result.Changed, want)
		}
	}
}

func TestFailureBeforeTheFirstMoveDoesNotReportPartialWork(t *testing.T) {
	s := planMeetingsMove(t)
	s.service.Layouts = blockedDestination{s.service.Layouts, "context/meetings"}
	failed := s.json(2, "migration", "apply")
	if failed.Outcome != "failure" || failed.ErrorCode != "migration_history" || failed.Recovery != "review_history" {
		t.Fatalf("failed first move: %+v", failed)
	}
	absent(t, "context")
	history := s.json(0, "migration", "list").Items
	if len(history) != 1 || history[0]["status"] != "interrupted" || history[0]["rollback"] != true {
		t.Fatalf("interrupted move: %+v", history)
	}
	undo := s.service.Run(app.Request{Command: "rollback"})
	if undo.Err != nil || undo.Changed {
		t.Fatalf("no files needed restoring: %+v", undo)
	}
	if read(t, "meetings/a.md") != "text" {
		t.Fatal("lost the original note")
	}
}

func TestPlanAndDoctorIdentifyEachPendingVersionAfterRollback(t *testing.T) {
	s := planMeetingsMove(t)
	s.applyAndCheck()
	write(t, "spaces.json", strings.Replace(meetings, `"meetings":"collection"`, `"notes":"collection"`, 1))
	s.applyMove("Shorten", "context/meetings=notes")
	s.run(0, "rollback")
	contains(t, s.run(1, "doctor").out, "move v2 context/meetings -> notes", "review migration plan")
	s.run(0, "rollback")
	lines := s.run(1, "doctor").out
	contains(t, lines, "move v1 meetings -> context/meetings", "move v2 context/meetings -> notes")
	plan := s.service.Plan(app.Target{})
	if plan.Err != nil {
		t.Fatal(plan.Err)
	}
	var moves []app.PlannedMove
	for _, item := range plan.Items {
		if move, ok := item.(app.PlannedMove); ok {
			moves = append(moves, move)
		}
	}
	if len(moves) != 2 || moves[0].Version != 1 || moves[1].Version != 2 || moves[1].From != "context/meetings" || moves[1].To != "notes" {
		t.Fatalf("pending versions: %+v", moves)
	}
}

type unreadableNote struct{ app.Files }

func (files unreadableNote) ReadFile(path string) ([]byte, error) {
	if strings.HasSuffix(path, "/links.md") {
		return nil, fs.ErrPermission
	}
	return files.Files.ReadFile(path)
}

func TestBothMigrationPreviewsReportUnreadableReferencesBeforeMoving(t *testing.T) {
	s := planMeetingsMove(t)
	write(t, "links.md", "[minutes](meetings/a.md)")
	s.service.Files = unreadableNote{s.service.Files}
	for _, cmd := range []string{"plan", "migration plan"} {
		got := s.service.Run(app.Request{Command: cmd})
		if !errors.Is(got.Err, fs.ErrPermission) || got.Changed {
			t.Fatalf("%s: %+v", cmd, got)
		}
	}
	absent(t, "context")
	folders(t, "meetings")
	s.run(0, "migrate")
	if got := s.service.Plan(app.Target{}); got.Err != nil {
		t.Fatalf("plan without pending moves: %v", got.Err)
	}
}
