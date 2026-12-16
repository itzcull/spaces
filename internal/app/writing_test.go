package app_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

const writing = `{
  "version":1, "name":"writing",
  "root":"root", "types":{
    "root":{"kind":"folder","requires":{"Notes":"notes","Archive":"archive"}},
    "notes":{"kind":"folder","accepts":["note","import"]},
    "archive":{"kind":"folder","accepts":["note"]},
    "note":{"kind":"file","extensions":["md"],"name":"([0-9]+-)?[a-z-]+","requires":{"sections":["Findings"]},
      "templates":{
        "plain":{"source":"templates/start.md","filename":"{slug}"},
        "series":{"source":"templates/start.md","filename":"{number}-{slug}"}
      }},
    "import":{"kind":"file","extensions":["pdf"],"name":".+"}
  },
  "exclude":["templates"]
}`

const findings = "## Findings\n"

func writingSpace(declaration string) app.Service {
	return treeService(map[string]string{
		"writing/spaces.json":         declaration,
		"writing/templates/start.md":  findings,
		"writing/Notes/10-old.md":     findings,
		"writing/Notes/2-other.md":    findings,
		"writing/Archive/21-other.md": findings,
	})
}

func newNote(template, folder string) app.Request {
	return app.Request{Command: "content create", Target: app.Target{Path: "writing"},
		Argument: "note", Title: "New note", Template: template, Folder: folder}
}

func TestNumberingUsesTheHighestMatchingNumberInTheSelectedFolder(t *testing.T) {
	svc := writingSpace(writing)
	got := svc.Run(newNote("series", "Notes"))
	if got.Err != nil || !got.Changed || got.Data != "Notes/11-new-note.md" {
		t.Fatalf("create: %+v", got)
	}
	data, err := svc.Files.ReadFile("writing/Notes/11-new-note.md")
	if err != nil || string(data) != findings {
		t.Fatalf("new note: %q, %v", data, err)
	}
	if report := svc.Check(app.Target{Path: "writing"}); report.Err != nil || report.Drift {
		t.Fatalf("after creation: %+v", report)
	}
}

func TestCreatingANoteNeverReplacesAnEditedFile(t *testing.T) {
	svc := writingSpace(writing)
	request := newNote("plain", "Notes")
	if result := svc.Run(request); result.Err != nil {
		t.Fatal(result.Err)
	}
	const path = "writing/Notes/new-note.md"
	const edited = findings + "local edits"
	if err := svc.Files.Replace(path, []byte(edited), 0644); err != nil {
		t.Fatal(err)
	}
	if got := svc.Run(request); got.Err == nil || got.Changed {
		t.Fatalf("duplicate: %+v", got)
	}
	if data, err := svc.Files.ReadFile(path); err != nil || string(data) != edited {
		t.Fatalf("edited note: %q, %v", data, err)
	}
}

func TestNoteCreationRejectsInvalidNamesAndChangedTemplatesBeforeWriting(t *testing.T) {
	for _, tc := range []struct{ name, title, template, path, reason string }{
		{"invalid title", "Invalid 4", findings, "invalid-4.md", "does not match"},
		{"missing heading", "New note", "modified", "new-note.md", "Findings"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := writingSpace(writing)
			if err := svc.Files.Replace("writing/templates/start.md", []byte(tc.template), 0644); err != nil {
				t.Fatal(err)
			}
			request := newNote("plain", "Notes")
			request.Title = tc.title
			got := svc.Run(request)
			if got.Err == nil || !strings.Contains(got.Err.Error(), tc.reason) || got.Changed {
				t.Fatalf("create: %+v", got)
			}
			if _, err := svc.Files.Lookup("writing/Notes/" + tc.path); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("%s should not exist: %v", tc.path, err)
			}
		})
	}
}

func TestOnlyTheSelectedInstanceOfASharedFolderTypeGetsTheNote(t *testing.T) {
	svc := treeService(map[string]string{
		"writing/spaces.json": `{"version":1,"name":"writing","root":"projects","types":{
 "projects":{"kind":"folder","accepts":["project"]},
 "project":{"kind":"folder","accepts":["note"]},
 "note":{"kind":"file","extensions":["md"],"templates":{"plain":{"source":"start.md","filename":"{slug}"}}}
 },"exclude":["start.md"]}`,
		"writing/start.md":   findings,
		"writing/alpha/a.md": findings,
		"writing/beta/b.md":  findings,
	})
	got := svc.Run(newNote("plain", "beta"))
	if got.Err != nil || got.Data != "beta/new-note.md" {
		t.Fatalf("create: %+v", got)
	}
	if _, err := svc.Files.Lookup("writing/alpha/new-note.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected note in alpha: %v", err)
	}
	if data, err := svc.Files.ReadFile("writing/beta/new-note.md"); err != nil || string(data) != findings {
		t.Fatalf("beta note: %q, %v", data, err)
	}
}
