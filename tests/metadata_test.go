package tests_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const labelled = `{"version":1,"name":"atlas","root":"home",
	"metadata":{"color":"#336699","session-label":"${SPACE_NAME} $(touch unexpected)","empty":""},
	"environment":{"LABEL":"${SPACE_ROOT}"},"types":{"home":{"kind":"folder"}}}`

func TestMetadataSurvivesConfigurationWithoutAffectingActivation(t *testing.T) {
	s := start(t)
	write(t, "input", labelled)
	s.run(0, "init", "atlas", "--config", "input")
	equalJSON(t, string(s.json(0, "config", "show", "atlas").Data), labelled)
	equalJSON(t, read(t, "atlas/.spaces/snapshot.json"), labelled)
	s.run(0, "trust", "./atlas")
	data := string(s.json(0, "env", "./atlas").Data)
	if strings.Contains(data, "color") || strings.Contains(data, "session-label") {
		t.Fatal("metadata changed the space environment")
	}
	write(t, "atlas/spaces.json", strings.Replace(labelled, "#336699", "#112233", 1))
	contains(t, s.run(0, "config", "diff", "atlas").out, "metadata", "#112233")
	contains(t, s.run(2, "env", "./atlas").err, "not trusted")
	s.run(0, "check", "atlas")
	absent(t, "atlas/unexpected", "unexpected")
}

func TestGetReadsOnlyLiteralStringsFromTheSelectedDeclaration(t *testing.T) {
	s := start(t)
	t.Setenv("SPACES_HOME", s.base)
	t.Setenv("HOST_TOKEN", "parent-private")
	write(t, "atlas/spaces.json", strings.Replace(labelled, `"root"`, `"description":"","root"`, 1))
	write(t, "atlas/child/spaces.json", study)
	must(t, os.Mkdir("atlas/child/sub", 0755))
	t.Chdir("atlas/child/sub")
	contains(t, s.run(0, "get", "name").out, "study")
	missing := s.json(1, "get", "metadata.color")
	if len(missing.Data) != 0 || len(missing.Items) != 1 || missing.Items[0]["reason"] != "missing_property" {
		t.Fatal("expected a missing property, not inherited metadata")
	}
	contains(t, s.run(1, "get", "environment.HOST_TOKEN", "atlas").out, "missing_property")
	for key, want := range map[string]string{
		"metadata.color": "#336699", "metadata.session-label": "${SPACE_NAME} $(touch unexpected)",
		"description": "", "metadata.empty": "", "environment.LABEL": "${SPACE_ROOT}", "types.home.kind": "folder",
	} {
		if got := s.run(0, "get", key, "atlas").out; got != want+"\n" {
			t.Fatalf("%s: got %q", key, got)
		}
	}
	if got := string(s.json(0, "get", "metadata.empty", "../..").Data); got != `""` {
		t.Fatalf("empty value lost: %s", got)
	}
	absent(t, filepath.Join(s.base, "state"), "unexpected", "../../unexpected")
	for _, args := range [][]string{{"get"}, {"get", ""}, {"get", "metadata..color"}, {"get", "metadata", "atlas"}, {"get", "version"}, {"get", "name", "child"}, {"get", "name", "atlas", "other"}, {"get", "name", "--config", "../spaces.json"}} {
		s.run(2, args...)
	}
	write(t, "../spaces.json", "invalid")
	contains(t, s.json(2, "get", "name").Error, "spaces.json")
}
