package app_test

import (
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

const workspace = `{
 "version":1,"name":"lab","root":"workspace","types":{
 "workspace":{"kind":"folder","requires":{"design":"domain","research":"domain","repos":"collection","empty":"empty"}},
 "domain":{"kind":"folder","requires":{"README.md":"index","domains":"domains"},"accepts":["note"]},
 "domains":{"kind":"folder","accepts":["domain"]},
 "index":{"kind":"file","extensions":["md"],"name":"README","requires":{"sections":["Scope"]}},
 "note":{"kind":"file","extensions":["md"]},
 "collection":{"kind":"folder","accepts":["repository","index"]},
 "repository":{"kind":"folder","name":"[a-z-]+"},
 "empty":{"kind":"folder","accepts":[]}
 }}`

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
