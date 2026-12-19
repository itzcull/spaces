package tests_test

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

type studyShell struct{ app.Processes }

func (studyShell) OpenShell(space app.Activation) (int, error) {
	if space.Name != "study" {
		return 1, nil
	}
	return 23, nil
}

func TestOpenReturnsTheTrustedShellExitCode(t *testing.T) {
	s := start(t)
	s.service.Processes = studyShell{}
	write(t, "study/spaces.json", study)
	s.run(0, "trust", "./study")
	s.run(23, "open", "./study")
}

func TestExplicitLocalDeclarationDoesNotConfuseObjectsWithScalarProperties(t *testing.T) {
	s := start(t)
	write(t, "spaces.json", study)
	s.run(0, "config", "validate", "--config", "spaces.json")
	contains(t, s.run(2, "get", "name.value").err, "expected an object")
	write(t, "spaces.json", `{"version":1,"name":"study","root":"home","types":{}}`)
	contains(t, s.run(2, "config", "validate").err, "provide local types")
}

func TestActivationPathsSelectOnlyTheSpecifiedRoot(t *testing.T) {
	s := start(t)
	write(t, "field notes/spaces.json", study)
	root := filepath.Join(s.base, "field notes")
	for _, selector := range []string{"./field notes", root} {
		got, err := s.service.ResolveActivation(selector)
		must(t, err)
		if got.Name != "study" || got.Path != root {
			t.Fatalf("%q selected %+v", selector, got)
		}
	}
	write(t, "field notes/src/file", "")
	if _, err := s.service.ResolveActivation("./field notes/src"); err == nil {
		t.Fatal("explicit path selected a parent space")
	}
	absent(t, "field notes/Notes", "field notes/.spaces", "state")
}

func TestActivationWithoutASelectorFindsTheNearestSpace(t *testing.T) {
	s := start(t)
	write(t, "spaces.json", `{"version":1,"name":"atlas","root":"tree","types":{"tree":{"kind":"folder"}},
		"environment":{"PARENT_ONLY":"atlas"}}`)
	write(t, "nested/spaces.json", study)
	write(t, "nested/src/file", "")
	t.Chdir("nested/src")

	got, err := s.service.ResolveActivation("")
	must(t, err)
	root := filepath.Join(s.base, "nested")
	if got.Path != root || !maps.Equal(got.Environment, map[string]string{"SPACE_ROOT": root, "SPACE_NAME": "study"}) {
		t.Fatalf("expected only the nested space's name and root, selected %+v", got)
	}
	write(t, "../spaces.json", "not JSON")
	if _, err := s.service.ResolveActivation(""); err == nil {
		t.Fatal("skipped a broken declaration")
	}
}

func TestActivationIDsSelectOnlyTheConfiguredSpacesHome(t *testing.T) {
	s := start(t)
	t.Setenv("HOME", filepath.Join(s.base, "home"))
	t.Setenv("SPACES_HOME", filepath.Join(s.base, "other spaces"))
	for _, dir := range []string{"study", "home/spaces/study", "other spaces/study"} {
		write(t, dir+"/spaces.json", study)
	}

	if got := s.run(0, "root", "study").out; got != filepath.Join(s.base, "study")+"\n" {
		t.Fatalf("root changed selectors: %q", got)
	}
	for _, base := range []string{"other spaces", "home/spaces"} {
		if base == "home/spaces" {
			must(t, os.Unsetenv("SPACES_HOME"))
		}
		got, err := s.service.ResolveActivation("study")
		must(t, err)
		if got.Name != "study" || got.Path != filepath.Join(s.base, base, "study") {
			t.Fatalf("expected study under %s, selected %+v", base, got)
		}
	}
}

func TestActivationIDsNeverSubstituteAnotherSpace(t *testing.T) {
	s := start(t)
	t.Setenv("SPACES_HOME", filepath.Join(s.base, "spaces"))
	write(t, "spaces/relay/spaces.json", study)
	write(t, "spaces/archive/study/spaces.json", study)
	write(t, "study/spaces.json", study)
	write(t, "Bad ID/spaces.json", study)

	for _, selector := range []string{"study", "relay", "Bad ID", "spaces/../study"} {
		if got, err := s.service.ResolveActivation(selector); err == nil {
			t.Errorf("%q unexpectedly selected %+v", selector, got)
		}
	}
}

func TestActivationIDsRequireAnAbsoluteUnlinkedBaseAndSpace(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", study)
	write(t, "outside/study/spaces.json", study)
	must(t, os.Symlink("outside", "linked-home"))
	must(t, os.Mkdir("linked-root", 0755))
	must(t, os.Symlink("../outside/study", "linked-root/study"))
	must(t, os.MkdirAll("linked-file/study", 0755))
	must(t, os.Symlink("../../outside/study/spaces.json", "linked-file/study/spaces.json"))

	for _, home := range []string{"", "outside", s.base + "/linked-home", s.base + "/linked-root", s.base + "/linked-file"} {
		t.Setenv("SPACES_HOME", home)
		if got, err := s.service.ResolveActivation("study"); err == nil {
			t.Errorf("SPACES_HOME=%q unexpectedly selected %+v", home, got)
		}
	}
}

func TestActivationExpandsOnlySpacePlaceholdersOnceAtTheSelectedRoot(t *testing.T) {
	s := start(t)
	t.Setenv("HOST_ONLY", "fixture-value")
	t.Setenv("SPACE_NAME", "parent")
	const input = `{
		"version":1,"name":"study","root":"tree","types":{"tree":{"kind":"folder"}},
		"environment":{
			"CONFIG_DIR":"${SPACE_ROOT}/.config",
			"LABEL":"${SPACE_NAME}:${SPACE_NAME}",
			"EMPTY":"",
			"TEXT":"${HOST_ONLY} $HOST_ONLY ${LABEL} $SPACE_NAME $(touch unexpected); *"
		}
	}`
	write(t, "field site/spaces.json", input)
	check := func(dir string) {
		t.Helper()
		root := filepath.Join(s.base, dir)
		got, err := s.service.ResolveActivation(root)
		must(t, err)
		want := map[string]string{
			"SPACE_ROOT": root, "SPACE_NAME": "study",
			"CONFIG_DIR": root + "/.config", "LABEL": "study:study", "EMPTY": "",
			"TEXT": "${HOST_ONLY} $HOST_ONLY ${LABEL} $SPACE_NAME $(touch unexpected); *",
		}
		if !maps.Equal(got.Environment, want) {
			t.Fatal("activation did not resolve just the declared settings and space variables")
		}
		if read(t, dir+"/spaces.json") != input || os.Getenv("SPACE_NAME") != "parent" {
			t.Fatal("activation lookup changed the declaration or caller")
		}
		absent(t, "unexpected", dir+"/unexpected", dir+"/.spaces", "state")
	}
	check("field site")
	must(t, os.Rename("field site", "archive ${SPACE_NAME}"))
	check("archive ${SPACE_NAME}")
}
