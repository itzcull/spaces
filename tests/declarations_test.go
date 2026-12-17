package tests_test

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestInvalidDeclarationsIdentifyTheProblemBeforeWriting(t *testing.T) {
	s := start(t)
	for _, tc := range []struct{ input, reason string }{
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"../work":"work"}},"work":{"kind":"folder","accepts":[]}}}`, "unsafe child"},
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"A":"one","a":"one"}},"one":{"kind":"folder","accepts":[]}}}`, "same path"},
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","requires":{"a":"unknown"}}}}`, "unknown type"},
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]},"note":{"kind":"file","extensions":["txt"],"name":""}}}`, "types.note"},
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}},"exclude":[".spaces"]}`, "unsafe exclude"},
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}},"unknown":1}`, "unknown field"},
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}},"name":"second"}`, "duplicate key"},
		{`{"version":1,"name":"study","root":"root","types":null}`, "null"},
		{`{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}}} {}`, "trailing"},
	} {
		write(t, "study/spaces.json", tc.input)
		result := s.json(2, "config", "validate", "study")
		contains(t, result.Error, tc.reason)
	}
	write(t, "study/spaces.json", `{"version":1,"name":"study","root":"r","types":{"r":{"kind":"folder"}},"Name":"other"}`)
	s.run(2, "config", "validate", "study")
	write(t, "input", `{"version":1,"name":"study","root":"r","types":{"r":{"kind":"folder","requires":{"../external":"x"}},"x":{"kind":"folder"}}}`)
	s.run(2, "init", "unsafe", "--config", "input")
	absent(t, "unsafe", "external")
}

func TestEnvironmentErrorsIdentifyTheKeyWithoutPrintingItsValue(t *testing.T) {
	s := start(t)
	for _, tc := range []struct{ settings, key string }{
		{`{"not-valid":"hidden"}`, "not-valid"},
		{`{"HOME":"hidden"}`, "HOME"},
		{`{"LABEL":"hidden\u0000"}`, "LABEL"},
		{`{"LABEL":["hidden"]}`, "LABEL"},
		{`{"LABEL":{"hidden":null}}`, "LABEL"},
		{`{"LABEL":"hidden","LABEL":""}`, "LABEL"},
	} {
		write(t, "spaces.json", strings.TrimSuffix(study, "}")+`,"environment":`+tc.settings+"}")
		for _, message := range []string{
			s.run(2, "config", "validate").err,
			s.json(2, "config", "validate").Error,
		} {
			contains(t, message, "environment", tc.key)
			if strings.Contains(message, "hidden") {
				t.Fatal("environment error disclosed a value")
			}
		}
	}
}

const research = `{
  "version":1,"name":"study","root":"root","namingRules":{"word":"[a-z]+"},"types":{
    "root":{"kind":"folder","requires":{"Client Work":"work"}},
    "work":{"kind":"folder","requires":{"Notes":"research"}},
    "research":{"kind":"folder","accepts":["note"]},
    "note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/word"},"requires":{"fields":["source"],"sections":["Findings"]},"templates":{"short":{"source":"templates/short.md","filename":"{slug}"}}}
  },"exclude":["templates"]
}`

func TestValidationChecksTheTemplateAndGeneratedFilename(t *testing.T) {
	s := start(t)
	const source = "study/templates/short.md"
	const valid = "---\nsource: site\n---\n# Findings\n"
	write(t, "study/spaces.json", research)
	reject := func(reason string) {
		t.Helper()
		contains(t, s.run(2, "config", "validate", "study").err, "types.note.templates.short", reason)
	}
	reject("templates/short.md")
	write(t, "note", valid)
	must(t, os.Mkdir("study/templates", 0755))
	must(t, os.Symlink(s.base+"/note", source))
	s.run(2, "config", "validate", "study")
	must(t, os.Remove(source))
	write(t, source, "# Findings\n")
	reject("source")
	write(t, source, "---\nsource: a\n---\n~~~\n# Findings\n~~~")
	reject("Findings")
	write(t, source, valid)
	write(t, "study/spaces.json", strings.Replace(research, "{slug}", "{date}-{slug}", 1))
	reject("filename")
	write(t, "study/spaces.json", research)
	s.run(0, "config", "validate", "study")
	equalJSON(t, string(s.json(0, "config", "show", "study").Data), research)
	s.run(0, "sync", "study")
	folders(t, "study/Client Work/Notes")
	entries, err := os.ReadDir("study")
	must(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if !slices.Equal(names, []string{"Client Work", "spaces.json", "templates"}) {
		t.Fatalf("unexpected files: %v", names)
	}
	if got := s.run(0, "sync", "study").out; got != "" {
		t.Fatalf("repeat sync: %s", got)
	}
}

func TestInitCopiesAReviewedDeclarationForAPathWithSpaces(t *testing.T) {
	s := start(t)
	contains(t, s.run(2, "init", "design room").err, "design room", "--config")
	write(t, "input", research+"\n")
	s.run(0, "init", "design room", "--config", "input")
	if read(t, "design room/spaces.json") != read(t, "input") {
		t.Fatal("init changed the declaration")
	}
	folders(t, "design room/Client Work/Notes")
	s.run(0, "check", "design room")
}

func TestEnvironmentSettingsStayLocalAndUnresolvedInConfiguration(t *testing.T) {
	s := start(t)
	t.Setenv("PROJECT_DIR", "parent")
	const input = `{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder"}},
		"environment":{"PROJECT_DIR":"${SPACE_ROOT}/field notes","LABEL":"","TEXT":"$(touch unexpected)"}}`
	write(t, "input", input)
	s.run(0, "init", "field site", "--config", "input")
	s.run(0, "config", "validate", "field site")
	equalJSON(t, string(s.json(0, "config", "show", "field site").Data), input)
	equalJSON(t, read(t, "field site/.spaces/snapshot.json"), input)
	write(t, "field site/nested/spaces.json", study)
	equalJSON(t, string(s.json(0, "config", "show", "field site/nested").Data), study)
	if os.Getenv("PROJECT_DIR") != "parent" {
		t.Fatal("reading the declaration changed the process environment")
	}
	absent(t, "unexpected", "field site/unexpected")

	write(t, "field site/spaces.json", strings.Replace(input, "field notes", "reports", 1))
	changes := s.json(0, "config", "diff", "field site").Items
	if len(changes) != 1 || changes[0]["key"] != "environment" {
		t.Fatalf("environment change: %+v", changes)
	}
}

func TestConfigDiffShowsAnEditToASharedNamingRule(t *testing.T) {
	s := start(t)
	const original = `{
		"version":1,"name":"study","root":"home","namingRules":{"slug":"[a-z]+"},
		"types":{
			"home":{"kind":"folder","namingRule":"[a-z]+","accepts":["note"]},
			"note":{"kind":"file","namingRule":{"$ref":"#/namingRules/slug"},"extensions":["md"]}
		}
	}`
	write(t, "input", original)
	s.run(0, "init", "study", "--config", "input")
	equalJSON(t, string(s.json(0, "config", "show", "study").Data), original)
	write(t, "study/spaces.json", strings.Replace(original, "[a-z]+", "[a-z-]+", 1))
	changes := s.json(0, "config", "diff", "study").Items
	if len(changes) != 1 || changes[0]["key"] != "namingRules" {
		t.Fatalf("changes: %+v", changes)
	}
	before, _ := changes[0]["before"].(string)
	after, _ := changes[0]["after"].(string)
	equalJSON(t, before, `{"slug":"[a-z]+"}`)
	equalJSON(t, after, `{"slug":"[a-z-]+"}`)
}

func TestAdoptionPreviewAndConfigDiffShowWhatWillChange(t *testing.T) {
	s := start(t)
	write(t, "study/AGENTS.md", "original")
	preview := s.json(0, "adopt", "study", "--dry-run")
	equalJSON(t, string(preview.Data), `{"version":1,"name":"study","root":"root","types":{"root":{"kind":"folder","accepts":[]}}}`)
	if len(preview.Items) != 2 || preview.Items[0]["path"] != "spaces.json" || preview.Items[1]["path"] != ".spaces/snapshot.json" {
		t.Fatalf("preview: %+v", preview)
	}
	absent(t, "study/.spaces", "study/spaces.json")
	s.run(0, "adopt", "study")
	s.run(2, "adopt", "study")
	s.run(0, "sync", "study")
	absent(t, "study/.agents")
	if read(t, "study/AGENTS.md") != "original" {
		t.Fatal("adoption changed existing instructions")
	}
	contains(t, s.run(1, "check", "study").out, "AGENTS.md: no_matching_type")
	write(t, "input", research)
	must(t, os.Mkdir("project", 0755))
	s.run(0, "adopt", "project", "--config", "input")
	next := strings.NewReplacer(`"accepts":["note"]`, `"accepts":[]`, `"exclude":["templates"]`, `"exclude":["tmp"]`).Replace(research)
	write(t, "project/spaces.json", next)
	changes := s.json(0, "config", "diff", "project").Items
	if len(changes) != 2 || changes[0]["key"] != "types" || changes[1]["key"] != "exclude" {
		t.Fatalf("changes: %+v", changes)
	}
}
