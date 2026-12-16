package tests_test

import (
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
)

const library = `{
  "version":1, "name":"study",
  "namingRules":{"note":"[a-z]+|[0-9]+","number":"[0-9]+"},
  "root":"root", "types":{
    "root":{"kind":"folder","requires":{"Notes":"notes"},"accepts":["readme"]},
    "notes":{"kind":"folder","requires":{"closed":"closed"},"accepts":["note","archive","special","subfolder"]},
    "subfolder":{"kind":"folder","accepts":["note","archive","special","subfolder"]},
    "closed":{"kind":"folder","accepts":[]},
    "readme":{"kind":"file","extensions":["md"],"name":"README"},
    "note":{"kind":"file","extensions":["md","txt"],"namingRule":{"$ref":"#/namingRules/note"}},
    "special":{"kind":"file","extensions":["md"],"name":"both"},
    "archive":{"kind":"file","extensions":["tar.gz"],"namingRule":{"$ref":"#/namingRules/number"}}
  },
  "exclude":["private","ignored.txt"]
}`

func contents(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	must(t, fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			tree[path+"/"] = ""
		} else {
			tree[path] = read(t, root+"/"+path)
		}
		return nil
	}))
	return tree
}

func TestCheckReportsOnlyUnexpectedPathsAndSyncPreservesThem(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", library)
	for _, p := range []string{"README.md", "Notes/deep/42.tar.gz", "Notes/abc.txt", "private/x", "ignored.txt", ".spaces/cache/x", ".git/x", "child/unknown"} {
		write(t, "study/"+p, "keep")
	}
	write(t, "study/child/spaces.json", "invalid")
	must(t, os.Mkdir("study/Notes/closed", 0755))
	s.run(0, "check", "study")
	must(t, os.Mkdir("study/empty", 0755))
	for _, p := range []string{"extra/a.md", "Notes/closed/sub/x.md", "Notes/both.md", "Notes/wrong.pdf", "Notes/bad1.md"} {
		write(t, "study/"+p, "keep")
	}
	before := contents(t, "study")
	items := s.json(1, "check", "study").Items
	want := []map[string]any{
		{"path": "Notes/bad1.md", "reason": "no_matching_type"},
		{"path": "Notes/both.md", "reason": "ambiguous_type"},
		{"path": "Notes/closed/sub", "reason": "no_matching_type"},
		{"path": "Notes/wrong.pdf", "reason": "no_matching_type"},
		{"path": "empty", "reason": "no_matching_type"},
		{"path": "extra", "reason": "no_matching_type"},
	}
	if !reflect.DeepEqual(items, want) {
		t.Fatalf("got %+v, want %+v", items, want)
	}
	s.run(0, "sync", "study")
	if !reflect.DeepEqual(contents(t, "study"), before) {
		t.Fatal("check or sync changed user content")
	}
}

func TestCheckReportsInvalidMetadataWithoutPrintingPrivateValues(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", strings.Replace(library, `"name":"README"`, `"name":"README","requires":{"fields":["owner"],"sections":["Status"]}`, 1))
	must(t, os.MkdirAll("study/Notes/closed", 0755))
	write(t, "study/README.md", "---\nprivate: [secret\n---\n```md\n# Status\n```\n")
	human := s.run(1, "check", "study")
	machine := s.run(1, "check", "study", "--json")
	if strings.Contains(human.out+human.err+machine.out+machine.err, "secret") {
		t.Fatal("check revealed private metadata")
	}
	contains(t, human.out, "README.md: missing_section: Status")
	items := decodeReceipt(t, machine, 1).Items
	want := []map[string]any{{"path": "README.md", "reason": "invalid_metadata"}, {"path": "README.md", "reason": "missing_section", "name": "Status"}}
	if !reflect.DeepEqual(items, want) {
		t.Fatalf("findings: %+v", items)
	}
}

const writing = `{
  "version":1, "name":"writing",
  "namingRules":{"note":"([0-9]+-)?[a-z-]+","nonempty":".+"},
  "root":"root", "types":{
    "root":{"kind":"folder","requires":{"Notes":"notes","Archive":"archive"}},
    "notes":{"kind":"folder","accepts":["note","import"]},
    "archive":{"kind":"folder","accepts":["note"]},
    "note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/note"},"requires":{"sections":["Findings"]},
      "templates":{
        "plain":{"source":"templates/start.md","filename":"{slug}"},
        "series":{"source":"templates/start.md","filename":"{number}-{slug}"}
      }},
    "import":{"kind":"file","extensions":["pdf"],"namingRule":{"$ref":"#/namingRules/nonempty"}}
  },
  "exclude":["templates"]
}`

func TestContentCreationPreservesEditsOnDiskAndRechecksTheTemplate(t *testing.T) {
	s := start(t)
	write(t, "writing/spaces.json", writing)
	write(t, "writing/templates/start.md", "## Findings\n")
	s.run(0, "sync", "writing")
	t.Chdir("writing")
	create := []string{"content", "create", "note", "New note", "--template", "plain", "--folder", "Notes"}
	s.run(0, create...)
	const path = "Notes/new-note.md"
	const edited = "## Findings\nlocal edits\n"
	write(t, path, edited)
	s.run(2, create...)
	if read(t, path) != edited {
		t.Fatal("a second create overwrote local edits")
	}
	s.run(0, "check")
	s.run(2, "content", "create", "note", "Invalid 4", "--template", "plain", "--folder", "Notes")
	absent(t, "Notes/invalid-4.md")
	write(t, "templates/start.md", "modified\n")
	contains(t, s.run(2, "content", "create", "note", "Next", "--template", "series", "--folder", "Notes").err, "Findings")
	absent(t, "Notes/1-next.md")
}

func TestContentCreationExplainsChoicesAndHonoursTheSelectedFolder(t *testing.T) {
	s := start(t)
	write(t, "writing/spaces.json", writing)
	for _, p := range []string{"templates/start.md", "Notes/10-old.md", "Notes/2-other.md", "Archive/21-other.md"} {
		write(t, "writing/"+p, "## Findings\n")
	}
	const config = "writing/spaces.json"
	contains(t, s.run(2, "content", "create", "import", "Report", "--config", config).err, "no templates")
	create := []string{"content", "create", "note", "New note", "--config", config}
	contains(t, s.run(2, create...).err, "--template", "plain", "series")
	series := append(create, "--template", "series")
	contains(t, s.run(2, series...).err, "--folder", "Archive", "Notes")
	note := s.json(0, append(series, "--folder", "Notes")...)
	equalJSON(t, string(note.Data), `"Notes/11-new-note.md"`)
	if read(t, "writing/Notes/11-new-note.md") != read(t, "writing/templates/start.md") {
		t.Fatal("template contents changed")
	}
	write(t, "writing/Archive/spaces.json", study)
	s.run(2, append(create, "--template", "plain", "--folder", "Archive")...)
	absent(t, "writing/Archive/new-note.md")
	overlapping := strings.Replace(writing, `"note","import"`, `"note","import","other"`, 1)
	write(t, config, strings.Replace(overlapping, `"import":{`, `"other":{"kind":"file","extensions":["md"],"name":"12-new-note"},"import":{`, 1))
	contains(t, s.run(2, append(series, "--folder", "Notes")...).err, "ambiguous_type")
	absent(t, "writing/Notes/12-new-note.md")
}
