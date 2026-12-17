package tests_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecUsesTheSelectedRootAndPreservesArgumentsAndStreams(t *testing.T) {
	s := start(t)
	t.Setenv("HOME", filepath.Join(s.base, "home"))
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("HOST_TOKEN", "fixture-only")
	t.Setenv("SPACES_HOME", filepath.Join(s.base, "field sites"))
	const root = "field sites/study"
	write(t, root+"/spaces.json", strings.TrimSuffix(study, "}")+`,"environment":{"PROFILE":"${SPACE_NAME} notes"}}`)
	s.run(0, "trust", "study")

	result := s.run(0, "exec", "study", "--", "printf", "<%s>\\n", "a b", "", "--json", "--", "$(touch unexpected)", "$HOME; *")
	if result.out != "<a b>\n<>\n<--json>\n<-->\n<$(touch unexpected)>\n<$HOME; *>\n" || result.err != "" {
		t.Fatalf("exec changed arguments: %+v", result)
	}
	write(t, root+"/report", "#!/bin/sh\necho local\n")
	must(t, os.Chmod(root+"/report", 0700))
	contains(t, s.run(0, "exec", "study", "--", "./report").out, "local")
	t.Setenv("PATH", ".")
	t.Chdir(root)
	contains(t, s.run(2, "exec", "study", "--", "report").err, "report")
	t.Chdir(s.base)
	t.Setenv("PATH", "/usr/bin:/bin")
	write(t, "input", "field report\n")
	input, err := os.Open("input")
	must(t, err)
	parent := os.Stdin
	defer func() { os.Stdin = parent; must(t, input.Close()) }()
	os.Stdin = input
	result = s.run(19, "exec", "./"+root, "--", "/bin/sh", "-c",
		`read -r line; echo "$PWD:$SPACE_ROOT:$PROFILE:$line:${HOST_TOKEN-unset}"; echo warning >&2; exit 19`)
	path := filepath.Join(s.base, root)
	if result.out != path+":"+path+":study notes:field report:unset\n" || result.err != "warning\n" {
		t.Fatal("exec did not preserve the approved environment, working directory or streams")
	}
	absent(t, root+"/Notes", root+"/unexpected", root+"/.spaces", "unexpected")
	must(t, os.Mkdir(root+"/src", 0755))
	t.Chdir(root + "/src")
	if got := s.run(0, "exec", "--", "pwd").out; got != path+"\n" {
		t.Fatalf("wrong enclosing space: %q", got)
	}
}

func TestExecRejectsUntrustedAndMalformedRequestsBeforeLaunch(t *testing.T) {
	s := start(t)
	t.Setenv("HOME", filepath.Join(s.base, "home"))
	write(t, "study/spaces.json", study)
	attempt := []string{"exec", "./study", "--", "/usr/bin/touch", "unexpected"}
	contains(t, s.run(2, attempt...).err, "not trusted")
	s.run(0, "trust", "./study")
	for _, args := range [][]string{
		{"exec", "./study"}, {"exec", "./study", "--"}, {"exec", "./study", "--", ""},
		{"exec", "./study", "/usr/bin/touch", "unexpected"},
		{"exec", "./study", "extra", "--", "/usr/bin/touch", "unexpected"},
		{"exec", "--config", "study/spaces.json", "--", "/usr/bin/touch", "unexpected"},
		{"exec", "./study", "--json", "--", "/usr/bin/touch", "unexpected"},
	} {
		s.run(2, args...)
	}
	contains(t, s.run(2, "exec", "./study", "--", "./missing").err, "missing")
	write(t, "study/spaces.json", study+"\n")
	contains(t, s.run(2, attempt...).err, "not trusted")
	absent(t, "study/unexpected", "unexpected")
}

func TestExecReturnsSignalStatus(t *testing.T) {
	s := start(t)
	t.Setenv("HOME", filepath.Join(s.base, "home"))
	write(t, "study/spaces.json", study)
	s.run(0, "trust", "./study")
	s.run(143, "exec", "./study", "--", "/bin/sh", "-c", "kill -TERM $$")
}
