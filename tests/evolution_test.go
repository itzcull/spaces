package tests_test

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const meetings = `{
  "version":1,"name":"study","root":"root","types":{
    "root":{"kind":"folder","requires":{"meetings":"collection"},"accepts":["text","extra"]},
    "collection":{"kind":"folder","accepts":["text"]},
    "text":{"kind":"file","extensions":["md"]},
    "extra":{"kind":"folder","accepts":[]}
  },"exclude":["private"]
}`

const contextualMeetings = `{
 "version":1,"name":"study","root":"root","types":{
 "root":{"kind":"folder","requires":{"context":"section"},"accepts":["text","extra"]},
 "section":{"kind":"folder","requires":{"meetings":"collection"}},
 "collection":{"kind":"folder","accepts":["text"]},
 "text":{"kind":"file","extensions":["md"]},
 "extra":{"kind":"folder","accepts":[]}
 },"exclude":["private"]}`

func planMeetingsMove(t *testing.T) session {
	t.Helper()
	s := start(t)
	write(t, "input", meetings)
	must(t, os.Mkdir("study", 0755))
	s.run(0, "adopt", "study", "--config", "input")
	t.Chdir("study")
	s.run(0, "sync")
	write(t, "meetings/a.md", "text")
	write(t, "meetings/a file.md", "another note")
	write(t, "spaces.json", contextualMeetings)
	s.run(0, "migration", "generate", "Move notes", "--move", "meetings=context/meetings")
	return s
}

func TestMigrationPlanLocatesOnlyAffectedLocalMarkdownLinks(t *testing.T) {
	s := planMeetingsMove(t)
	s.run(0, "migration", "generate", "Move notes")
	absent(t, "context", ".spaces/migrations/002-move-notes.json")
	if read(t, ".spaces/migrations/001-move-notes.json") == "" {
		t.Fatal("missing migration")
	}
	write(t, "cases.md", `[mixed](MEETINGS/Board(East).md)
[escaped](meetings/Board\(East\).md)`)
	write(t, "README.md", `[notes](meetings/a.md)
[Angle](<meetings/a file.md>) [Encoded](%6Deetings/a%20file.md#intro)
[Outside](https://example.org/meetings/a.md)`)
	write(t, "links.md", `[minutes][report]
[report]: <meetings/a file.md> "Report"
[note]: meetings/a.md#top
`+"`[sample](meetings/a.md)` [actual](meetings/a.md)\n"+
		"```markdown\n[example](meetings/a.md)\n```\n"+
		"~~~\n[example]: meetings/a.md\n~~~")
	write(t, "nested/spaces.json", "invalid")
	for _, path := range []string{"private/link.md", "nested/link.md"} {
		write(t, path, "[notes](../meetings/a.md)")
	}
	type link struct {
		file, target string
		line         int
	}
	var got []link
	var columns []float64
	for _, item := range s.json(0, "migration", "plan").Items {
		file, ok := item["referrer"].(string)
		if !ok {
			continue
		}
		target, _ := item["target"].(string)
		line, _ := item["line"].(float64)
		got = append(got, link{file, target, int(line)})
		if file == "README.md" && line == 2 {
			col, _ := item["column"].(float64)
			columns = append(columns, col)
		}
	}
	want := []link{
		{"README.md", "meetings/a.md", 1},
		{"README.md", "meetings/a file.md", 2},
		{"README.md", "meetings/a file.md", 2},
		{"cases.md", "MEETINGS/Board(East).md", 1},
		{"cases.md", "meetings/Board(East).md", 2},
		{"links.md", "meetings/a file.md", 2},
		{"links.md", "meetings/a.md", 3},
		{"links.md", "meetings/a.md", 4},
	}
	if !slices.Equal(got, want) || len(columns) != 2 || columns[0] <= 0 || columns[1] <= columns[0] {
		t.Fatalf("references: %+v, columns: %v", got, columns)
	}
	preview := s.run(0, "plan").out
	contains(t, preview, "README.md:2:")
	if strings.Contains(preview, "mkdir context/meetings") {
		t.Fatal("plan proposes creating a move destination")
	}
	s.run(2, "sync")
	absent(t, "context")
}

func TestLaterLayoutsCannotReuseHistoricalEndpoints(t *testing.T) {
	s := planMeetingsMove(t)
	s.run(0, "migration", "apply")
	write(t, "spaces.json", meetings)
	s.run(2, "migration", "generate", "Revisit", "--move", "context/meetings=meetings")
	archive := strings.NewReplacer(`"context":"section"`, `"meetings":"section"`, `"meetings":"collection"`, `"archive":"collection"`).Replace(contextualMeetings)
	write(t, "spaces.json", archive)
	s.run(2, "migration", "generate", "Reuse ancestor", "--move", "context/meetings=meetings/archive")
	write(t, "spaces.json", strings.Replace(contextualMeetings, `"context":"section"`, `"context":"section","meetings":"extra"`, 1))
	s.run(2, "sync")
	absent(t, "meetings")
}

func TestRollbackRestoresOneLocalVersionAtATimeAndProtectsLaterEdits(t *testing.T) {
	s := planMeetingsMove(t)
	s.run(0, "migration", "apply")
	if items := s.json(0, "migration", "show", "1").Items; len(items) != 1 || items[0]["status"] != "applied" {
		t.Fatalf("first version: %+v", items)
	}
	write(t, "spaces.json", strings.Replace(meetings, `"meetings":"collection"`, `"notes":"collection"`, 1))
	s.applyMove("Shorten", "context/meetings=notes")
	must(t, os.CopyFS("../copy", os.DirFS(".")))
	undo := s.json(0, "migration", "rollback")
	equalJSON(t, string(undo.Data), `{"version":2,"restored":["context/meetings"]}`)
	if read(t, "context/meetings/a.md") != "text" {
		t.Fatal("second rollback lost content")
	}
	s.run(0, "migration", "rollback")
	if read(t, "meetings/a.md") != "text" {
		t.Fatal("first rollback lost content")
	}
	s.run(0, "migration", "plan")
	s.applyAndCheck()
	s.run(2, "migration", "rollback", "../copy")
	versions := s.json(0, "migration", "list").Items
	if len(versions) != 2 || versions[0]["rollback"] != false || versions[1]["rollback"] != true {
		t.Fatalf("eligible versions: %+v", versions)
	}
	write(t, "notes/a.md", "edit")
	changed := s.json(0, "migration", "show", "2").Items
	if len(changed) != 1 || changed[0]["rollback"] != false {
		t.Fatalf("edited version: %+v", changed)
	}
	reason, _ := changed[0]["rollbackReason"].(string)
	contains(t, reason, "changed")
	contains(t, s.run(0, "migration", "list").out, "rollback=false", "changed")
	warnings := s.json(1, "doctor").Items
	if !slices.ContainsFunc(warnings, func(item map[string]any) bool {
		reason, _ := item["reason"].(string)
		return item["severity"] == "warning" && strings.Contains(reason, "rollback blocked")
	}) {
		t.Fatalf("doctor: %+v", warnings)
	}
	s.run(0, "check")
	if result := s.json(2, "rollback"); result.ErrorCode != "rollback_blocked" {
		t.Fatalf("rollback: %+v", result)
	}
	s.run(0, "migration", "create", "Review")
	s.run(2, "migration", "apply")
	if read(t, "notes/a.md") != "edit" {
		t.Fatal("lost later edits")
	}
}

func TestUnsafeMoveProposalsLeaveTheReviewedSnapshotIntact(t *testing.T) {
	s := start(t)
	parent := strings.Replace(meetings, `"meetings":"collection"`, `"meetings":"collection","spaces":"extra"`, 1)
	write(t, "input", parent)
	s.run(0, "init", "parent", "--config", "input")
	t.Chdir("parent")
	s.run(0, "init", "spaces/child")
	const snapshot = ".spaces/snapshot.json"
	before := read(t, snapshot)
	write(t, "spaces.json", strings.Replace(parent, `"spaces":"extra"`, `"practices":"extra"`, 1))
	contains(t, s.run(2, "migration", "generate", "Move children", "--move", "spaces=practices").err, "child space")
	if read(t, snapshot) != before || read(t, "spaces/child/spaces.json") == "" {
		t.Fatal("proposal changed baseline or child space")
	}
	absent(t, ".spaces/migrations")
	s.run(0, "init", "annex")
	write(t, "occupied/note", "preserve")
	for _, dest := range []string{"annex/calls", "occupied"} {
		layout := strings.Replace(parent, `"meetings":"collection"`, `"occupied":"collection"`, 1)
		if dest == "annex/calls" {
			layout = strings.NewReplacer(`"meetings":"collection"`, `"annex":"section"`, `"collection":{`, `"section":{"kind":"folder","requires":{"calls":"collection"}},"collection":{`).Replace(parent)
		}
		write(t, "spaces.json", layout)
		got := s.json(2, "migration", "generate", "Impossible", "--move", "meetings="+dest)
		if got.ErrorCode != "migration_endpoint" || got.Details["resource"] != "meetings" || got.Details["from"] != "meetings" || got.Details["to"] != dest || got.Recovery != "review_endpoints" {
			t.Fatalf("unsafe destination %s: %+v", dest, got)
		}
		contains(t, got.Error, dest)
		if read(t, snapshot) != before || read(t, "occupied/note") != "preserve" {
			t.Fatal("proposal changed baseline or occupied destination")
		}
		absent(t, ".spaces/migrations", "annex/calls")
	}
}

func TestAnExternallyAppliedMoveIsNotARollbackWarning(t *testing.T) {
	s := planMeetingsMove(t)
	s.applyAndCheck()
	must(t, os.CopyFS("../clone", os.DirFS(".")))
	s.run(0, "migrate", "../clone")
	result := s.json(0, "doctor", "../clone")
	if len(result.Items) != 1 || result.Items[0]["severity"] != "ok" {
		t.Fatalf("external move: %+v", result)
	}
	s.run(2, "rollback", "../clone")
}

func TestUnreviewedRelocationBlocksWritesButCanBePreviewed(t *testing.T) {
	s := start(t)
	write(t, "input", meetings)
	s.run(0, "init", "study", "--config", "input")
	write(t, "study/spaces.json", contextualMeetings)
	contains(t, s.run(0, "plan", "study").out, "ambiguous identity change")
	contains(t, s.run(1, "check", "study").out, "ambiguous identity change")
	contains(t, s.run(1, "doctor", "study").out, "pending layout change", "review migration plan")
	result := s.json(2, "sync", "study", "--recursive")
	if result.Phase != "preflight" {
		t.Fatalf("unreviewed move: %+v", result)
	}
	s.run(2, "content", "create", "text", "New", "--config", "study/spaces.json")
	absent(t, "study/context")
	folders(t, "study/meetings")
}

func TestUnreviewedRelocationDoesNotHideOtherDrift(t *testing.T) {
	s := start(t)
	declaration := `{"version":1,"name":"study","root":"home","types":{
		"home":{"kind":"folder","requires":{"README.md":"index","Notes":"notes"}},
		"index":{"kind":"file","extensions":["md"],"requires":{"sections":["Purpose"]}},
		"notes":{"kind":"folder"}}}`
	write(t, "input", declaration)
	s.run(0, "init", "study", "--config", "input")
	write(t, "study/spaces.json", strings.Replace(declaration, "Notes", "Logs", 1))
	write(t, "study/README.md", "# Study")
	write(t, "study/stray.txt", "preserve")

	want := []map[string]any{
		{"kind": "ambiguous"},
		{"path": "Logs", "status": "missing"},
		{"path": "Notes", "reason": "no_matching_type"},
		{"path": "README.md", "reason": "missing_section", "name": "Purpose"},
		{"path": "stray.txt", "reason": "no_matching_type"},
	}
	if got := s.json(1, "check", "study"); !reflect.DeepEqual(got.Items, want) {
		t.Fatalf("check hid drift: %+v", got.Items)
	}
	contains(t, s.run(1, "check", "study", "--recursive").out, "missing Logs", "missing_section: Purpose", "stray.txt: no_matching_type")
	contains(t, s.run(1, "doctor", "study").out, "pending layout change", "Logs: missing", "missing_section: Purpose", "stray.txt: no_matching_type")
	absent(t, "study/Logs")
	folders(t, "study/Notes")
	if read(t, "study/stray.txt") != "preserve" {
		t.Fatal("check changed a user file")
	}
}

func TestPendingMovesBlockContentCreationAndFreshSyncOfOldPaths(t *testing.T) {
	s := planMeetingsMove(t)
	contains(t, s.run(2, "content", "create", "text", "New").err, "pending moves")
	must(t, os.CopyFS("../clone", os.DirFS(".")))
	contains(t, s.run(2, "sync", "--fresh", "../clone").err, "historical source")
	write(t, "spaces.json", strings.Replace(contextualMeetings, `["private"]`, `["meetings/private"]`, 1))
	if result := s.json(2, "migrate"); result.ErrorCode != "migration_endpoint" {
		t.Fatalf("move of excluded content: %+v", result)
	}
	contains(t, s.run(2, "doctor").out, "review both migration paths")
	absent(t, "context")
	folders(t, "meetings")
}

func TestLinkPreviewsUseCharacterColumnsAndIgnoreCodeAndNonLocalTargets(t *testing.T) {
	s := planMeetingsMove(t)
	write(t, "guide.md", "é [note](meetings/a.md)\n"+
		"`[inline](meetings/a.md)`\n"+
		"``outer ` [nested](meetings/a.md) ``\n"+
		"```md\n```not a close\n[code](meetings/a.md)\n```\n"+
		"[absolute](/meetings/a.md) [remote](meetings/x:y) [broken](meetings/%xx)\n")
	write(t, "unlisted/sub/guide.md", "[local](../../meetings/a.md)")
	must(t, os.Mkdir("example.md", 0755))
	for _, args := range [][]string{{"plan"}, {"migration", "plan"}} {
		text := s.run(0, args...).out
		contains(t, text, "guide.md:1:10 -> meetings/a.md", "unlisted/sub/guide.md:1:9 -> meetings/a.md")
		if strings.Count(text, "review reference") != 2 {
			t.Fatalf("unexpected links in %s: %s", args, text)
		}
	}
}

func TestAppliedAndPendingVersionsRemainDistinctInTheHistory(t *testing.T) {
	s := planMeetingsMove(t)
	s.applyAndCheck()
	write(t, "spaces.json", strings.Replace(meetings, `"meetings":"collection"`, `"notes":"collection"`, 1))
	s.run(0, "migration", "generate", "Shorten", "--move", "context/meetings=notes")
	contains(t, s.run(0, "migration", "show", "2").out, "002 Shorten pending", `"from": "context/meetings"`, `"to": "notes"`)
	plan := s.json(0, "migration", "plan").Items
	if len(plan) != 1 || plan[0]["definition"] == nil || plan[0]["definition"] == "" {
		t.Fatalf("plan did not identify the reviewed move: %+v", plan)
	}
	s.run(0, "migration", "apply")
	contains(t, s.run(0, "rollback").out, "restored context/meetings", "rolled back v2")
}
