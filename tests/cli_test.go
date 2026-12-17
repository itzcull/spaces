package tests_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const study = `{"version":1,"name":"study","root":"root","types":{
 "root":{"kind":"folder","requires":{"Notes":"notes"}},
 "notes":{"kind":"folder","accepts":[]}}}`

func TestHelpDescribesSupportedCommandsOnly(t *testing.T) {
	s := start(t)
	help := s.run(0, "--help").out
	contains(t, help, "--recursive", "--move", "--dry-run", "config validate", "migration generate")
	for _, group := range []string{"skill", "repo", "decision", "meeting"} {
		if strings.Contains("\n"+help, "\n"+group+" ") {
			t.Fatalf("unexpected command %s", group)
		}
		contains(t, s.run(2, group).err, "unknown command")
	}
	result := decodeReceipt(t, s.run(0, "--json", "config", "--help"), 0)
	contains(t, string(result.Data), "show")
}

func TestJSONErrorsRespectFlagOrderAndRejectConflictingSelectors(t *testing.T) {
	s := start(t)
	s.run(0, "init", "relay")
	write(t, "study/spaces.json", study)
	for _, args := range [][]string{{"check", "--bad-flag", "--json"}, {"check", "--json", "--bad-flag"}} {
		output := s.run(2, args...)
		contains(t, decodeReceipt(t, output, 2).Error, "bad-flag")
		if output.err != "" {
			t.Fatalf("JSON error also written to stderr: %q", output.err)
		}
	}
	for _, args := range [][]string{
		{"sync", "--config=missing.json", "--json"},
		{"sync", "--config=", "--json"},
		{"sync", "--config", "./relay/spaces.json", "--config=./study/spaces.json", "--json"},
		{"sync", "--config=", "--config", "./relay/spaces.json", "--json"},
		{"sync", "./study", "--config", "./relay/spaces.json", "--json"},
		{"check", "--config", "relay/spaces.json", "--config", "study/spaces.json", "--json=1"},
		{"check", "--config", "relay/spaces.json", "--config", "study/spaces.json", "--json=TRUE"},
		{"--json=true", "check", "--config=relay/spaces.json", "--config", "--json=false"},
	} {
		got := decodeReceipt(t, s.run(2, args...), 2)
		if got.ErrorCode != "invalid_selector" || got.Root != "" || got.Error == "" {
			t.Fatalf("%q: %+v", args, got)
		}
	}
	s.run(2, "list", "--config", "missing")
	s.run(2, "sync", "study", "--recursive", "--fresh")
	absent(t, "study/Notes")
}

func TestRelativeAndAbsoluteDeclarationsSelectTheSameSpace(t *testing.T) {
	s := start(t)
	s.run(0, "init", "relay")
	relative := s.json(0, "config", "show", "--config", "./relay/spaces.json")
	absolute := s.json(0, "config", "show", "--config", filepath.Join(s.base, "relay/spaces.json"))
	if relative.Root != filepath.Join(s.base, "relay") || relative.Source != filepath.Join(relative.Root, "spaces.json") || relative.Root != absolute.Root || relative.Source != absolute.Source {
		t.Fatalf("relative: %+v, absolute: %+v", relative, absolute)
	}
	equalJSON(t, string(relative.Data), read(t, "relay/spaces.json"))
}

func TestCurrentAndRootIdentifyTheNearestSpace(t *testing.T) {
	s := start(t)
	s.run(0, "init", "parent")
	write(t, "parent/my project/spaces.json", study)
	root := filepath.Join(s.base, "parent/my project")
	must(t, os.MkdirAll("parent/my project/src/api", 0755))
	t.Chdir("parent/my project/src/api")

	if got := s.run(0, "current").out; got != "study\n" {
		t.Fatalf("current: %q", got)
	}
	if got := s.run(0, "root").out; got != root+"\n" {
		t.Fatalf("root: %q", got)
	}
	result := s.json(0, "current", "..")
	if result.Root != root || result.Source != filepath.Join(root, "spaces.json") {
		t.Fatalf("current: %+v", result)
	}
	equalJSON(t, string(result.Data), `"study"`)
	if got := s.run(0, "current", "--config", "../../../spaces.json").out; got != "parent\n" {
		t.Fatalf("explicit declaration: %q", got)
	}
	s.run(2, "root", "--config", "../spaces.json")
	s.run(2, "root", "missing")
	s.run(2, "list")
	absent(t, "../../Notes", "../../.spaces")
}

func TestDiscoveryDoesNotSkipAnInvalidOrLinkedDeclaration(t *testing.T) {
	s := start(t)
	write(t, "spaces.json", study)
	write(t, "nested/spaces.json", "not JSON")
	contains(t, s.run(2, "current", "nested").err, "nested/spaces.json")
	must(t, os.Remove("nested/spaces.json"))
	must(t, os.Symlink("../spaces.json", "nested/spaces.json"))
	contains(t, s.run(2, "root", "nested").err, "nested/spaces.json")
}

func TestDiscoveryOutsideASpaceReportsTheStartingDirectory(t *testing.T) {
	s := start(t)
	result := s.json(2, "current")
	contains(t, result.Error, "spaces.json", s.base)
}

func TestInspectPlanAndCheckReportDriftWithoutWriting(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", study)
	if got := s.run(0, "list", "study").out; got != "study "+s.base+"/study\n" {
		t.Fatalf("list: %s", got)
	}
	contains(t, s.run(0, "inspect", "study").out, "missing Notes")
	must(t, os.Symlink(s.base, "study/Notes"))
	contains(t, s.run(0, "inspect", "study").out, "conflict Notes")
	must(t, os.Remove("study/Notes"))
	result := s.json(1, "check", "study")
	if result.Outcome != "drift" || !reflect.DeepEqual(result.Items, []map[string]any{{"path": "Notes", "status": "missing"}}) {
		t.Fatalf("check: %+v", result)
	}
	contains(t, s.run(0, "plan", "study").out, "mkdir Notes")
	absent(t, "study/Notes", "state")
	s.run(0, "sync", "study")
	folders(t, "study/Notes")
	if got := s.run(0, "sync", "study").out; got != "" {
		t.Fatalf("repeated sync: %s", got)
	}
	s.run(0, "check", "study")
	write(t, "study/spaces.json", "not JSON")
	contains(t, s.run(2, "check", "study").err, "spaces.json")
}

func TestCommandHelpShowsOnlyApplicableOptions(t *testing.T) {
	s := start(t)
	for _, command := range []string{"init", "adopt"} {
		help := s.run(0, command, "--help").out
		contains(t, help, "spaces "+command+" ./study --config", "--config", command+"  ")
		if strings.Contains(help, "--move") || strings.Contains(help, "--recursive") {
			t.Fatalf("unrelated flags for %s: %s", command, help)
		}
	}
	contains(t, s.run(0, "sync", "--help").out, "--recursive", "--fresh", "separately")
	contains(t, s.run(2, "unknown", "--help").err, "unknown command")
	equalJSON(t, string(s.json(0, "--version").Data), `"spaces dev"`)
}

func TestUsageErrorsStopBeforeTheCommandCanWrite(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", study)
	for _, tc := range []struct {
		args   []string
		reason string
	}{
		{[]string{"sync", "study", "--dry-run"}, "--dry-run"},
		{[]string{"sync", "study", "other"}, "conflicting selectors"},
		{[]string{"sync", ""}, "empty space root"},
		{[]string{"content", "create", "note"}, "TYPE"},
		{[]string{"content", "create", "note", "Title", "extra"}, "TYPE"},
		{[]string{"migration", "generate"}, "one argument"},
		{[]string{"migration", "show", "1", "2"}, "one argument"},
	} {
		got := s.json(2, tc.args...)
		contains(t, got.Error, tc.reason)
		if got.Root != "" || got.Retryable {
			t.Fatalf("%v: %+v", tc.args, got)
		}
	}
	human := s.run(2, "sync", "study", "--unknown", "--", "--json")
	contains(t, human.err, "unknown")
	if human.out != "" {
		t.Fatalf("--json after -- changed output: %s", human.out)
	}
	absent(t, "study/Notes", "state")
}

func TestHumanPreviewDoesNotWriteUntilAdoptionIsConfirmed(t *testing.T) {
	s := start(t)
	write(t, "input", study)
	must(t, os.Mkdir("study", 0755))
	preview := s.run(0, "adopt", "study", "--config", "input", "--dry-run")
	contains(t, preview.out, "Preview only: "+s.base+"/study", "Notes", "configured")
	absent(t, "study/spaces.json", "study/.spaces", "study/Notes")
	s.run(0, "adopt", "study", "--config", "input")
	equalJSON(t, s.run(0, "config", "show", "study").out, study)
}
