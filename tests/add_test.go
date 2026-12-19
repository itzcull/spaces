package tests_test

import (
	"os"
	"testing"
)

func TestAddPinsATypedImportWithoutReplacingLocalRules(t *testing.T) {
	s := withRegistry(t)
	s.run(0, "init", "project")
	s.run(0, "add", "skill-collection", "project")
	local := "project/.spaces/types/registry.json"
	original := read(t, local)
	declaration := read(t, "project/spaces.json")
	contains(t, declaration, "sha256", "2.0.0", "skill-collection")
	s.run(2, "add", "skill-collection", "project")
	equalJSON(t, read(t, "project/spaces.json"), declaration)
	s.service.Registry = nil
	contains(t, s.run(0, "config", "show", "project").out, "registry-skill-collection")
	s.run(0, "check", "project")
	write(t, local, original+" ")
	contains(t, s.run(2, "check", "project").err, "digest mismatch")
}

func TestAddRejectsCollisionsBeforeChangingTheSpace(t *testing.T) {
	s := withRegistry(t)
	const local = `{"version":1,"name":"notes","root":"home","types":{"home":{"kind":"folder"},"team-skill":{"kind":"file","extensions":["md"]}}}`
	write(t, "notes/spaces.json", local)
	s.run(2, "add", "skill-collection", "notes", "--alias", "team")
	s.run(2, "add", "skill-collection", "notes", "--alias", "../outside")
	s.run(2, "add", "agent-skills", "notes")
	s.run(2, "add")
	absent(t, "notes/.spaces")
	must(t, os.Symlink(s.base, "notes/.spaces"))
	s.run(2, "add", "skill-collection", "notes")
	absent(t, "types")
	if read(t, "notes/spaces.json") != local {
		t.Fatal("local declaration changed")
	}
}

func TestAddDoesNotOverwriteAnUntrackedBundle(t *testing.T) {
	s := withRegistry(t)
	s.run(0, "init", "demo")
	path := "demo/.spaces/types/local.json"
	write(t, path, "keep")
	s.run(2, "add", "skill-collection", "demo", "--alias", "local")
	if read(t, path) != "keep" {
		t.Fatal("lost local changes")
	}
	s.run(0, "add", "skill-collection", "demo", "--alias", "shared")
	contains(t, s.run(0, "config", "show", "demo").out, "shared-skill-collection")
}
