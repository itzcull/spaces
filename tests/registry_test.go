package tests_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

func withRegistry(t *testing.T) session {
	root, err := filepath.Abs("..")
	must(t, err)
	s := start(t)
	s.service.Registry = func(name string) ([]byte, error) { return fs.ReadFile(os.DirFS(root), name) }
	return s
}

func TestRegistryFailuresLeaveLocalFilesAlone(t *testing.T) {
	s := start(t)
	s.run(0, "init", "local")
	before := read(t, "local/spaces.json")
	s.service.OpenGitHub = func(string, string) (app.RegistrySource, error) { return app.RegistrySource{}, fs.ErrPermission }
	contains(t, s.run(2, "add", "org/repo/book#v1.0.0", "local").err, "permission")
	contains(t, s.run(2, "registry", "show", "org/repo/"+strings.Repeat("x", 512)+"#v1.0.0").err, "512")
	files := map[string]string{}
	s.service.Registry = func(path string) ([]byte, error) {
		data, ok := files[path]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return []byte(data), nil
	}
	s.service.OpenGitHub = func(string, string) (app.RegistrySource, error) {
		return app.RegistrySource{Read: s.service.Registry, BaseURL: "http://untrusted/"}, nil
	}
	const index = "registry/registry.json"
	s.run(2, "registry", "list")
	for _, bad := range []string{
		`{`, `{}`, `{"version":1,"spaces":["a","a"],"types":{}}`,
		`{"version":1,"spaces":["a"],"types":{"a":"1.0.0"}}`,
		`{"version":1,"spaces":[],"types":{"a":"latest"}}`,
		`{"version":1,"spaces":[],"types":{},"requiredFiles":{"missing":{}}}`,
	} {
		files[index] = bad
		s.run(2, "registry", "list")
	}
	files[index] = `{"version":1,"spaces":["book"],"types":{"chapter":"1.0.0"}}`
	s.run(2, "registry", "show", "book")
	files["registry/types/chapter/1.0.0.json"] = "{}"
	contains(t, s.run(2, "add", "org/repo/chapter#v1.0.0", "local").err, "HTTPS")
	files["registry/spaces/book/spaces.json"] = "not JSON"
	s.run(2, "registry", "show", "book")
	s.run(2, "check", "--definition", "book", "local")
	files["registry/types/chapter/1.0.0.json"] = strings.Repeat(" ", 1<<20) + "{}"
	contains(t, s.run(2, "add", "chapter", "local").err, "1 MiB")
	absent(t, "local/.spaces/types")
	if read(t, "local/spaces.json") != before {
		t.Fatal("changed local declaration")
	}
}

func TestPinnedRulesReportMissingFoldersAndExcessPermissions(t *testing.T) {
	s := withRegistry(t)
	must(t, os.Mkdir("repo", 0755))
	contains(t, s.run(1, "check", "repo", "--definition", "agent-skills").out, "skills")
	must(t, os.Chmod("repo", 0755))
	index := `{"version":1,"spaces":["private"],"types":{}}`
	s.service.Registry = func(path string) ([]byte, error) {
		if path == "registry/registry.json" {
			return []byte(index), nil
		}
		return []byte(`{"version":1,"name":"private","root":"home","types":{"home":{"kind":"folder","maxMode":"0700"}}}`), nil
	}
	contains(t, s.run(1, "check", "repo", "--definition", "private").out, "0700")
	index = `{"version":1,"spaces":["private"],"types":{},"requiredFiles":{"private":{"home":"../secret"}}}`
	contains(t, s.run(2, "check", "repo", "--definition", "private").err, "invalid required file")
	absent(t, "repo/spaces.json", "repo/.spaces")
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
