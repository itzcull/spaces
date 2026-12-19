package tests_test

import (
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

func TestExternalRegistryInstallsReviewedJSONAndChecksOffline(t *testing.T) {
	s := withRegistry(t)
	const sha = "1234567890abcdef1234567890abcdef12345678"
	const base = "https://raw.githubusercontent.com/acme/standards/" + sha + "/"
	const bundle = "acme/standards/skill-collection#v2.0.0"
	const starter = "acme/standards/agent-skills#" + sha
	s.service.OpenGitHub = func(repo, ref string) (app.RegistrySource, error) {
		if repo != "acme/standards" || (ref != sha && ref != "v2.0.0") {
			t.Fatal(repo, ref)
		}
		return app.RegistrySource{Read: s.service.Registry, BaseURL: base}, nil
	}
	contains(t, s.run(0, "registry", "list", "acme/standards#"+sha).out, "agent-skills")
	preview := s.json(0, "registry", "show", bundle)
	if preview.Source != base+"registry/types/skill-collection/2.0.0.json" {
		t.Fatal(preview.Source)
	}
	contains(t, string(preview.Data), "namingRule")
	s.run(0, "init", "new", "--from", starter)
	s.run(0, "init", "example")
	s.run(0, "add", bundle, "example")
	contains(t, read(t, "example/spaces.json"), preview.Source, "sha256", "2.0.0")
	s.service.Registry = nil
	s.service.OpenGitHub = func(string, string) (app.RegistrySource, error) {
		t.Fatal("check must stay offline")
		return app.RegistrySource{}, nil
	}
	s.run(0, "check", "new")
	s.run(0, "check", "example")
	s.run(2, "check", "new", "--definition", starter)
}

func TestRejectUnsafeSourcesBeforeRetrieval(t *testing.T) {
	s := withRegistry(t)
	s.service.OpenGitHub = func(string, string) (app.RegistrySource, error) {
		t.Fatal("unexpected request")
		return app.RegistrySource{}, nil
	}
	for _, ref := range []string{"acme/repo/item", "acme/repo/item#main", "acme/repo/item#1234567", "https://example.com/item#v1.0.0", "acme/../item#v1.0.0", "acme/repo/%2e%2e#v1.0.0", "acme/repo/item#v1.0.0?x", "acme/repo/item#" + strings.Repeat("a", 41)} {
		s.run(2, "registry", "show", ref)
		s.run(2, "init", "new", "--from", ref)
	}
	absent(t, "new")
}

func TestInvalidPublisherDataCannotChangeTheSpace(t *testing.T) {
	s := withRegistry(t)
	s.run(0, "init", "local")
	before := read(t, "local/spaces.json")
	readLocal := s.service.Registry
	for _, item := range []string{"not JSON", `{"version":1,"types":{},"release":"1.0.0"}`, `{"version":1,"types":{"skill-collection":null},"release":"2.0.0"}`} {
		s.service.OpenGitHub = func(string, string) (app.RegistrySource, error) {
			return app.RegistrySource{BaseURL: "https://raw.githubusercontent.com/acme/repo/" + strings.Repeat("a", 40) + "/", Read: func(path string) ([]byte, error) {
				if path == "registry/registry.json" {
					return readLocal(path)
				}
				return []byte(item), nil
			}}, nil
		}
		s.run(2, "add", "acme/repo/skill-collection#v2.0.0", "local")
		s.run(2, "init", "new", "--from", "acme/repo/agent-skills#v2.0.0")
	}
	absent(t, "local/.spaces/types", "new")
	if read(t, "local/spaces.json") != before {
		t.Fatal("changed declaration")
	}
}
