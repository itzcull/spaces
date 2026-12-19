package tests_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func withRegistry(t *testing.T) session {
	root, err := filepath.Abs("..")
	must(t, err)
	s := start(t)
	s.service.Registry = func(name string) ([]byte, error) { return fs.ReadFile(os.DirFS(root), name) }
	return s
}

func TestBrowseTheRegistryOutsideASpace(t *testing.T) {
	s := withRegistry(t)
	contains(t, s.run(0, "registry", "list").out, "agent-skills", "skill-collection", "2.0.0")
	contains(t, string(s.json(0, "registry", "show", "agent-skills").Data), "repository", "skills")
	contains(t, s.run(0, "registry", "show", "skill-collection").out, "2.0.0", "namingRule")
	s.run(2, "registry", "show", "../unknown")
	s.run(2, "registry", "show")
	s.run(2, "registry", "list", "extra")
	absent(t, "spaces.json", ".spaces")
}

func TestStartFromARegistrySpaceAndOwnTheCopy(t *testing.T) {
	s := withRegistry(t)
	s.run(0, "init", "notes", "--from", "agent-skills")
	s.service.Registry = nil
	s.run(0, "check", "notes")
	write(t, "notes/skills/Bad_Name/SKILL.md", "")
	contains(t, s.run(1, "check", "notes").out, "Bad_Name")
	write(t, "notes/spaces.json", `{"version":1,"name":"mine","root":"home","types":{"home":{"kind":"folder"}}}`)
	s.run(0, "check", "notes")
}

func TestRejectConflictingOrUnknownStartersBeforeWriting(t *testing.T) {
	s := withRegistry(t)
	s.run(2, "init", "notes", "--from", "skill-collection")
	s.run(2, "init", "notes", "--from", "agent-skills", "--config", "other")
	s.run(2, "init", "notes", "--from=")
	s.run(2, "sync", "notes", "--from", "agent-skills")
	absent(t, "notes")
	write(t, "existing/skills/sample/SKILL.md", "")
	s.run(0, "adopt", "existing", "--from", "agent-skills", "--dry-run")
	absent(t, "existing/spaces.json")
	s.run(0, "adopt", "existing", "--from", "agent-skills")
	s.run(0, "check", "existing")
}
