package tests_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvShowsOnlyApprovedSpaceSettingsWithoutActivating(t *testing.T) {
	s := start(t)
	t.Setenv("SPACES_HOME", filepath.Join(s.base, "field sites"))
	t.Setenv("HOST_TOKEN", "fixture-only")
	t.Setenv("SPACE_NAME", "parent")
	const input = `{"version":1,"name":"atlas","root":"tree","types":{"tree":{"kind":"folder"}},
		"environment":{"PROFILE":"${SPACE_ROOT}/${SPACE_NAME}","MESSAGE":"one\ntwo","EMPTY":""}}`
	root := filepath.Join(s.base, "field sites", "atlas")
	write(t, root+"/spaces.json", input)
	s.run(0, "trust", "atlas")
	want := map[string]string{
		"SPACE_NAME": "atlas", "SPACE_ROOT": root, "PROFILE": root + "/atlas",
		"MESSAGE": "one\ntwo", "EMPTY": "",
	}
	data, err := json.Marshal(want)
	must(t, err)
	equalJSON(t, string(s.json(0, "env", "atlas").Data), string(data))
	equalJSON(t, string(s.json(0, "env", "./field sites/atlas").Data), string(data))

	must(t, os.Mkdir(root+"/src", 0755))
	t.Chdir(root + "/src")
	text := s.run(0, "env").out
	expected := "EMPTY=\"\"\nMESSAGE=\"one\\ntwo\"\nPROFILE=\"" + root + "/atlas\"\nSPACE_NAME=\"atlas\"\nSPACE_ROOT=\"" + root + "\"\n"
	if text != expected {
		t.Fatal("env output must contain only sorted, quoted settings")
	}
	if os.Getenv("SPACE_NAME") != "parent" || read(t, "../spaces.json") != input {
		t.Fatal("env modified the caller or declaration")
	}
	absent(t, "../.spaces")
}

func TestEnvDoesNotExposeUnapprovedOrInvalidSettings(t *testing.T) {
	s := start(t)
	const path = "study/spaces.json"
	reject := func(reason string) {
		t.Helper()
		result := s.json(2, "env", "./study")
		contains(t, result.Error, reason)
		if len(result.Data) != 0 || strings.Contains(result.Error, "hidden") {
			t.Fatal("env disclosed an unapproved setting")
		}
	}
	reject("spaces.json")
	write(t, path, "broken")
	reject("spaces.json")
	write(t, path, strings.TrimSuffix(study, "}")+`,"environment":{"LABEL":"hidden"}}`)
	reject("not trusted")
	absent(t, "state")
	s.run(0, "trust", "./study")
	write(t, path, read(t, path)+"\n")
	reject("not trusted")
}
