package app_test

import (
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

const workspace = `{
 "version":1,"name":"lab","root":"workspace","namingRules":{"slug":"[a-z-]+"},"types":{
 "workspace":{"kind":"folder","requires":{"design":"domain","research":"domain","repos":"collection","empty":"empty"}},
 "domain":{"kind":"folder","requires":{"README.md":"index","domains":"domains"},"accepts":["note"]},
 "domains":{"kind":"folder","accepts":["domain"]},
 "index":{"kind":"file","extensions":["md"],"name":"README","requires":{"sections":["Scope"]}},
 "note":{"kind":"file","extensions":["md"]},
 "collection":{"kind":"folder","accepts":["repository","index"]},
 "repository":{"kind":"folder","namingRule":{"$ref":"#/namingRules/slug"}},
 "empty":{"kind":"folder","accepts":[]}
 }}`

func TestEachDomainRequiresItsOwnIndexAndCollection(t *testing.T) {
	svc := treeService(map[string]string{
		"lab/spaces.json":                  workspace,
		"lab/design/README.md":             "# Scope",
		"lab/design/domains/sub/README.md": "# Scope",
		"lab/repos/project-a/spaces.json":  "invalid",
		"lab/repos/project-a/notes.txt":    "private",
	})
	target := app.Target{Path: "lab", Recursive: true}
	if got := svc.Sync(target); got.Err != nil {
		t.Fatal(got.Err)
	}
	for _, p := range []string{"research/domains", "design/domains/sub/domains", "empty"} {
		if info, err := svc.Files.Lookup("lab/" + p); err != nil || !info.IsDir() {
			t.Errorf("missing %s: %v", p, err)
		}
	}
	if _, err := svc.Files.Lookup("lab/research/README.md"); err == nil {
		t.Fatal("sync created a user file")
	}
	got := svc.Check(app.Target{Path: "lab"})
	if got.Err != nil || !got.Drift || len(got.Items) != 1 || got.Items[0] != (app.FileFinding{Path: "research/README.md", Reason: "missing_file"}) {
		t.Fatalf("check: %+v", got)
	}
	if err := svc.Files.CreateFile("lab/research/README.md", []byte("# Scope")); err != nil {
		t.Fatal(err)
	}
	if got := svc.Check(target); got.Err != nil || got.Drift || len(got.Items) != 1 {
		t.Fatalf("recursive check: %+v", got)
	}
}

func TestCheckRejectsUnexpectedEmptyFoldersAndWrongKinds(t *testing.T) {
	svc := treeService(map[string]string{"lab/spaces.json": workspace, "lab/repos/notes.txt": "", "lab/design/README.md": "# Missing", "lab/research/README.md/file": "x"})
	for _, p := range []string{"lab/empty/extra", "lab/repos/Bad Name", "lab/design/domains", "lab/research/domains"} {
		if err := svc.Files.EnsureDir(p); err != nil {
			t.Fatal(err)
		}
	}
	got := svc.Check(app.Target{Path: "lab"})
	if got.Err != nil || !got.Drift {
		t.Fatalf("check: %+v", got)
	}
	for _, item := range got.Items {
		f, ok := item.(app.FileFinding)
		if !ok {
			t.Fatalf("unexpected finding: %v", item)
		}
		if f.Reason != map[string]string{"empty/extra": "no_matching_type", "repos/Bad Name": "no_matching_type", "repos/notes.txt": "no_matching_type", "design/README.md": "missing_section", "research/README.md": "wrong_kind"}[f.Path] {
			t.Errorf("unexpected: %v", f)
		}
	}
	if len(got.Items) != 5 {
		t.Fatalf("findings: %v", got.Items)
	}
}
