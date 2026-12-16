package app_test

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

func TestCheckMatchesPunctuationInLiteralNamesExactly(t *testing.T) {
	svc := treeService(map[string]string{
		"lab/spaces.json": `{"version":1,"name":"lab","root":"home","types":{
			"home":{"kind":"folder","accepts":["release"]},
			"release":{"kind":"folder","name":"v1.0","accepts":["archive"]},
			"archive":{"kind":"file","name":"data[1]","extensions":["tar.gz"]}
		}}`,
		"lab/v1.0/data[1].tar.gz": "",
		"lab/v1.0/data1.tar.gz":   "",
		"lab/v1x0/data[1].tar.gz": "",
	})
	got := svc.Check(app.Target{Path: "lab"})
	want := []any{
		app.FileFinding{Path: "v1.0/data1.tar.gz", Reason: "no_matching_type"},
		app.FileFinding{Path: "v1x0", Reason: "no_matching_type"},
	}
	if got.Err != nil || !got.Drift || !slices.Equal(got.Items, want) {
		t.Fatalf("got %+v, want %v", got, want)
	}
}

func TestInlineRulesNeverLookUpMatchingKeys(t *testing.T) {
	svc := treeService(map[string]string{
		"lab/spaces.json": `{
			"version":1,"name":"lab","root":"home","namingRules":{"slug":"[a-z]+"},
			"types":{
				"home":{"kind":"folder","namingRule":"lab|studio","accepts":["note"]},
				"note":{"kind":"file","namingRule":"slug","extensions":["md"]}
			}
		}`,
		"lab/slug.md":  "",
		"lab/other.md": "",
	})
	got := svc.Check(app.Target{Path: "lab"})
	want := []any{app.FileFinding{Path: "other.md", Reason: "no_matching_type"}}
	if got.Err != nil || !got.Drift || !slices.Equal(got.Items, want) {
		t.Fatalf("got %+v, want %v", got, want)
	}
}

func TestCheckAppliesOneNamingRuleToWholeFolderNamesAndFileStems(t *testing.T) {
	svc := treeService(map[string]string{
		"lab/spaces.json": `{
			"version":1,"name":"lab","root":"home","namingRules":{"slug":"[a-z]+(-[a-z]+)*"},
			"types":{
				"home":{"kind":"folder","accepts":["project"]},
				"project":{"kind":"folder","namingRule":{"$ref":"#/namingRules/slug"},"accepts":["note"]},
				"note":{"kind":"file","namingRule":{"$ref":"#/namingRules/slug"},"extensions":["md"]}
			}
		}`,
		"lab/field-trip/notes.md":  "",
		"lab/field-trip/notes2.md": "",
		"lab/field-trip2/notes.md": "",
	})
	got := svc.Check(app.Target{Path: "lab"})
	want := []any{
		app.FileFinding{Path: "field-trip/notes2.md", Reason: "no_matching_type"},
		app.FileFinding{Path: "field-trip2", Reason: "no_matching_type"},
	}
	if got.Err != nil || !got.Drift || !slices.Equal(got.Items, want) {
		t.Fatalf("got %+v, want %v", got, want)
	}
}

type unreadableAttachment struct{ app.Files }

func (f unreadableAttachment) ReadFile(p string) ([]byte, error) {
	if p == "lab/data.pdf" {
		return nil, fs.ErrPermission
	}
	return f.Files.ReadFile(p)
}

func TestCheckReportsOnlyMissingRequirementsAndSkipsAttachmentContents(t *testing.T) {
	svc := treeService(map[string]string{
		"lab/spaces.json": `{"version":1,"name":"lab","root":"root","namingRules":{"word":"[a-z]+"},"types":{"root":{"kind":"folder","accepts":["note","attachment"]},
 "note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/word"},"requires":{"fields":["source","owner"],"sections":["Question","Results"]}},
 "attachment":{"kind":"file","extensions":["pdf"],"name":"data"}}}`,
		"lab/data.pdf": "",
		"lab/bad.md":   "---\nowner: [private\n---\n## Question\n# Results\n",
		"lab/empty.md": "    # Question\n\n~~~\n## Results\n~~~\n",
		"lab/good.md":  "---\r\nextra: 1\r\nowner: A\r\nsource: B\r\n---\r\n# Extra\r\n## Results\r\n\r\nQuestion\r\n===\r\n",
	})
	svc.Files = unreadableAttachment{svc.Files}
	got := svc.Check(app.Target{Path: "lab"})
	want := []any{
		app.FileFinding{Path: "bad.md", Reason: "invalid_metadata"},
		app.FileFinding{Path: "empty.md", Reason: "missing_field", Name: "source"},
		app.FileFinding{Path: "empty.md", Reason: "missing_field", Name: "owner"},
		app.FileFinding{Path: "empty.md", Reason: "missing_section", Name: "Question"},
		app.FileFinding{Path: "empty.md", Reason: "missing_section", Name: "Results"},
	}
	if got.Err != nil || !got.Drift || !slices.Equal(got.Items, want) {
		t.Fatalf("got %+v, want %v", got, want)
	}
}

func TestMarkdownChecksIncludeNestedHeadingsButNotUnterminatedMetadata(t *testing.T) {
	svc := treeService(map[string]string{
		"lab/spaces.json": `{"version":1,"name":"lab","root":"home","types":{
 "home":{"kind":"folder","accepts":["note"]},
 "note":{"kind":"file","extensions":["md"],"requires":{"sections":["Summary"]}}}}`,
		"lab/quoted.md": "> ## Summary\n",
		"lab/open.md":   "---\nsource: site\n# Summary\n",
	})
	got := svc.Check(app.Target{Path: "lab"})
	want := []any{
		app.FileFinding{Path: "open.md", Reason: "invalid_metadata"},
		app.FileFinding{Path: "open.md", Reason: "missing_section", Name: "Summary"},
	}
	if got.Err != nil || !got.Drift || !slices.Equal(got.Items, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
