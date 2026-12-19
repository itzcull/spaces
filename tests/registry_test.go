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

func TestGoProjectRequiresAModuleFileWithoutRunningGo(t *testing.T) {
	s := withRegistry(t)
	s.run(0, "init", "project", "--from", "go-project")
	contains(t, s.run(1, "check", "project").out, "go.mod")
	absent(t, "project/go.mod")
	write(t, "project/go.mod", "")
	write(t, "project/main.go", "")
	write(t, "project/go.sum", "")
	write(t, "project/internal/example/example.go", "")
	s.run(0, "check", "project")
	s.run(0, "check", "project", "--definition", "go-project")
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

func TestRegistryCheckIgnoresLocalPolicyAndDoesNotInstallIt(t *testing.T) {
	s := withRegistry(t)
	check := []string{"check", "repo", "--definition", "agent-skills"}
	write(t, "repo/skills/one/SKILL.md", "plain text")
	write(t, "repo/skills/one/LICENSE", "")
	write(t, "repo/skills/one/more/example", "")
	s.run(0, check...)
	absent(t, "repo/spaces.json", "repo/.spaces")
	write(t, "repo/spaces.json", `{"version":1,"name":"local","root":"free","types":{"free":{"kind":"folder"}}}`)
	write(t, "repo/skills/two/skill.md", "")
	s.run(0, "check", "repo")
	contains(t, s.run(1, check...).out, "two/SKILL.md")
	write(t, "repo/skills/two/spaces.json", "{}")
	s.run(2, check...)
	s.run(2, append(check, "--recursive")...)
	s.run(2, "check", "--definition", "unknown")
	s.run(2, "check", "--definition", "agent-skills", "--config", "repo/spaces.json")
}

func TestRegistryChecksRefuseLinkedSkills(t *testing.T) {
	s := withRegistry(t)
	write(t, "repo/skills/one/SKILL.md", "")
	must(t, os.Symlink("one", "repo/skills/two"))
	s.run(2, "check", "repo", "--definition", "agent-skills")
}
