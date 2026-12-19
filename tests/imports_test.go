package tests_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fieldBundle = `{"version":1,"release":"1.0.0","namingRules":{"slug":"[a-z]+","other":"x"},
"types":{
	"projects":{"kind":"folder","accepts":["repository"]},
	"repository":{"kind":"folder","namingRule":{"$ref":"#/namingRules/slug"},"requires":{"Notes":"notes"}},
	"notes":{"kind":"folder","accepts":["notes","note"]},
	"note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/slug"}},
	"unused":{"kind":"folder"}
}}`

const bundlePath = "/.spaces/types/field.json"

func projectDeclaration(name, bundle string) string {
	return fmt.Sprintf(`{"version":1,"name":%q,"root":"home",
	"imports":{"field":{"types":["projects"],"release":"1.0.0","sha256":"%x"}},
	"namingRules":{"slug":"[0-9]+"},
	"types":{"home":{"kind":"folder","requires":{"Projects":"field-projects"}},
	"repository":{"kind":"folder"}}}`, name, sha256.Sum256([]byte(bundle)))
}

func TestImportedDependenciesUseTheirOwnScopeAndExpandLikeLocalRules(t *testing.T) {
	s := start(t)
	for _, root := range []string{"atlas", "relay"} {
		write(t, root+bundlePath, fieldBundle)
		write(t, root+"/spaces.json", projectDeclaration(root, fieldBundle))
		s.run(0, "config", "validate", root)
		contains(t, s.run(0, "plan", root).out, "Projects")
		absent(t, root+"/Projects")
		s.run(0, "sync", root)
		write(t, root+"/Projects/alpha/Notes/sub/day.md", "log")
		s.run(0, "check", root)
		if got := s.json(0, "sync", root); len(got.Items) != 0 {
			t.Fatal("second sync changed the layout")
		}
	}
	effective := string(s.json(0, "config", "show", "atlas").Data)
	if strings.Contains(effective, "unused") || strings.Contains(effective, "field-other") || strings.Contains(effective, "imports") {
		t.Fatal("exported unrelated rules or retained live imports in effective settings")
	}
	contains(t, effective, "field-repository", "field-note", "#/namingRules/field-slug")
	write(t, "local/spaces.json", effective)
	for _, root := range []string{"local", "atlas"} {
		write(t, root+"/Projects/alpha/Notes/Bad.md", "")
		contains(t, s.run(1, "check", root).out, "Bad.md", "no_matching_type")
	}
	updated := strings.Replace(fieldBundle, "[a-z]+", "[A-Z]+", 1)
	write(t, "atlas"+bundlePath, updated)
	contains(t, s.run(2, "plan", "atlas").err, "digest")
	write(t, "atlas/spaces.json", projectDeclaration("atlas", updated))
	contains(t, s.run(0, "config", "diff", "atlas").out, "field-slug", "[A-Z]+")
	contains(t, s.run(1, "check", "atlas").out, "Projects/alpha")
	s.run(0, "check", "relay")
}

func TestImportedLayoutChangesStillRequireReviewedMoves(t *testing.T) {
	s := start(t)
	write(t, "atlas"+bundlePath, fieldBundle)
	write(t, "atlas/spaces.json", projectDeclaration("atlas", fieldBundle))
	must(t, os.MkdirAll("atlas/Projects/alpha", 0755))
	s.run(0, "sync", "atlas")
	folders(t, "atlas/Projects/alpha/Notes")
	updated := strings.NewReplacer("Notes", "Log", "1.0.0", "1.1.0").Replace(fieldBundle)
	write(t, "atlas"+bundlePath, updated)
	write(t, "atlas/spaces.json", strings.Replace(projectDeclaration("atlas", updated), "1.0.0", "1.1.0", 1))
	contains(t, s.run(0, "config", "diff", "atlas").out, "Projects/alpha/Notes", "Projects/alpha/Log", "ambiguous")
	contains(t, s.run(2, "sync", "atlas").err, "migration generate")
	folders(t, "atlas/Projects/alpha/Notes")
	absent(t, "atlas/Projects/alpha/Log")
}

func TestImportFailuresStopBeforeWritesAndIdentifyTheSource(t *testing.T) {
	s := start(t)
	const root = "atlas"
	reject := func(declaration, reason string) {
		t.Helper()
		write(t, root+"/spaces.json", declaration)
		r := s.json(2, "sync", root)
		contains(t, r.Error, reason, "imports.")
		if r.ErrorCode != "invalid_import" || r.Details["source"] == "" || r.Details["chain"] == "" {
			t.Fatalf("expected actionable import details: %+v", r)
		}
		absent(t, root+"/Projects", root+"/.spaces/snapshot.json", "state")
	}
	input := projectDeclaration(root, fieldBundle)
	reject(input, "regular file")
	write(t, "outside", fieldBundle)
	must(t, os.MkdirAll(root+"/.spaces/types", 0755))
	must(t, os.Symlink(filepath.Join(s.base, "outside"), root+bundlePath))
	reject(input, "linked")
	must(t, os.Remove(root+bundlePath))
	write(t, root+bundlePath, fieldBundle)
	for _, tc := range []struct{ from, to, reason string }{
		{`"field":`, `"../field":`, "alias"},
		{`"types":["projects"]`, `"types":["Bad"]`, "invalid type key"},
		{`"types":["projects"]`, `"types":["missing"]`, "missing"},
		{`"types":["projects"]`, `"types":["projects","projects"]`, "repeated"},
		{`"types":["projects"]`, `"types":[]`, "types"},
		{`"release":"1.0.0"`, `"release":"2.0.0"`, "release"},
		{`"release":"1.0.0"`, `"release":"latest"`, "release"},
		{`"release"`, `"url":"file:///elsewhere","release"`, "HTTPS"},
		{`"sha256":"`, `"sha256":"X`, "sha256"},
		{`"repository":`, `"field-repository":`, "collision"},
		{`"slug":`, `"field-slug":`, "collision"},
	} {
		changed := strings.Replace(input, tc.from, tc.to, 1)
		reject(changed, tc.reason)
	}
	for _, tc := range []struct{ from, to, reason string }{
		{`"unused":{"kind":"folder"}`, `"unused":{"kind":"unknown"}`, "kind"},
		{`"unused":{"kind":"folder"}`, `"unused":{"kind":"folder","namingRule":"` + strings.Repeat("x", 4097) + `"}`, "expression"},
		{`"version":1`, `"version":2`, "version"},
		{`"version":1`, `"version":1,"imports":{"back":{}}`, "imports"},
		{`"version":1`, `"version":1,"environment":{}`, "environment"},
		{`"extensions"`, `"templates":{},"extensions"`, "templates"},
		{`"kind":"file"`, `"kind":"wrong"`, "kind"},
		{`"unused":{"kind":"folder"}`, `"unused":{"kind":"folder","requires":{"child":"unused"}}`, "cycle"},
		{`"Notes":"notes"`, `"../Notes":"notes"`, "unsafe"},
		{`"Notes":"notes"`, `"notes":"repository"`, "cycle"},
		{`"Notes":"notes"`, `"Notes":"home"`, "home"},
		{`"slug":"[a-z]+"`, `"slug":"["`, "slug"},
		{`"slug":"[a-z]+"`, `"slug":"` + strings.Repeat("x", 4097) + `"`, "expression"},
		{`"slug":"[a-z]+"`, `"absent":"x"`, "slug"},
		{`"kind":"file"`, `"kind":"file","name":"` + strings.Repeat("x", 1<<20) + `"`, "large"},
	} {
		bundle := strings.Replace(fieldBundle, tc.from, tc.to, 1)
		write(t, root+bundlePath, bundle)
		reject(projectDeclaration(root, bundle), tc.reason)
	}
	var types strings.Builder
	for i := range 1001 {
		fmt.Fprintf(&types, `"folder%d":{"kind":"folder"},`, i)
	}
	large := strings.Replace(fieldBundle, `"types":{`, `"types":{`+types.String(), 1)
	write(t, root+bundlePath, large)
	reject(projectDeclaration(root, large), "1000 definitions")
	write(t, "input", input)
	s.run(2, "init", "new", "--config", "input")
	must(t, os.Mkdir("existing", 0755))
	s.run(2, "adopt", "existing", "--config", "input")
	absent(t, "new", "existing/spaces.json", "existing/.spaces")
}

func TestImportCycleIdentifiesThePathFromTheSelectedType(t *testing.T) {
	s := start(t)
	broken := strings.NewReplacer(
		`"Notes":"notes"`, `"nested":"repository"`,
		`"unused":{"kind":"folder"}`, `"archive":{"kind":"folder","requires":{"nested":"repository"}}`,
	).Replace(fieldBundle)
	write(t, "atlas"+bundlePath, broken)
	write(t, "atlas/spaces.json", projectDeclaration("atlas", broken))

	r := s.json(2, "sync", "atlas")
	contains(t, r.Details["reason"], "cycle")
	contains(t, r.Details["chain"], "imports.field -> types.projects -> types.repository -> types.repository")
	contains(t, s.run(2, "sync", "atlas").err, r.Details["chain"], "cycle")
	absent(t, "atlas/Projects", "atlas/.spaces/snapshot.json", "state")
}

func TestImportChainStopsRecursiveSyncBeforeParentChanges(t *testing.T) {
	s := start(t)
	s.run(0, "init", "parent")
	snapshot := read(t, "parent/.spaces/snapshot.json")
	write(t, "parent/spaces.json", study)
	broken := strings.Replace(fieldBundle, `"Notes":"notes"`, `"Notes":"home"`, 1)
	write(t, "parent/child"+bundlePath, broken)
	write(t, "parent/child/spaces.json", projectDeclaration("child", broken))
	r := s.json(2, "sync", "--recursive", "parent")
	contains(t, r.Details["chain"], "projects", "repository", "home")
	contains(t, r.Details["source"], ".spaces/types/field.json")
	if r.Phase != "discovery" || read(t, "parent/.spaces/snapshot.json") != snapshot {
		t.Fatal("invalid child import did not stop discovery")
	}
	absent(t, "parent/Notes", "parent/child/Projects", "state")
}
