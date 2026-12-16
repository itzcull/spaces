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
		contains(t, decodeReceipt(t, s.run(2, args...), 2).Error, "bad-flag")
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
