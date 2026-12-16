package schema_test

import (
	"os"
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

func compileSchema(t *testing.T) *jsonschema.Schema {
	t.Helper()
	schema, err := jsonschema.NewCompiler().Compile("space.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

func accepts(t *testing.T, schema *jsonschema.Schema, declaration string) error {
	t.Helper()
	value, err := jsonschema.UnmarshalJSON(strings.NewReader(declaration))
	if err != nil {
		t.Fatal(err)
	}
	return schema.Validate(value)
}

// An editor and the CLI must give the same answer about a declaration.
func TestSchemaAgreesWithTheCLI(t *testing.T) {
	const v1 = `{"version":1,"name":"study",`
	const pin = `0123456789abcdef0123456789abcdef01234567`
	valid := []string{
		`{}`,
		`{"templates":[]}`,
		`{"templates":["base","domain","knowledge","maintenance"],"directories":["work/notes"]}`,
		`{"files":{"guide.md":"text"},"skills":{"note":"abc"},"policies":{"work":"xyz"}}`,
		`{"migrations":[[{"from":"old","to":"new"}]]}`,
		`{"version":1,"name":"study"}`,
		v1 + `"description":"","layout":{},"conventions":{},"skills":{},"repos":{},"spaces":{"eng":{}}}`,
		v1 + `"layout":{"decisions":"context/decisions","reports":"my reports"}}`,
		v1 + `"conventions":{"decisions":{"filename":"{date}-{number}-{slug}.md","template":"./notes/decision.md","skill":"./skills/write"},"meetings":{"filename":"{slug}_{date}.md"}}}`,
		v1 + `"conventions":{"decisions":{"template":"builtin:decision","skill":"builtin:spaces-decisions"}}}`,
		v1 + `"skills":{"research":{"source":"./skills/research"},"coach":{"source":"https://example.org/kit.git","ref":"` + pin + `","path":"bundles/coach"}}}`,
		v1 + `"repos":{"a":{"url":"https://example.org/team/a.git","branch":"main","purpose":"x","description":"y"},"b":{"url":"git@example.org:team/b.git","branch":"release/1"},"c":{"url":"ssh://git@example.org/c","branch":"main"},"d":{"url":"file:///srv/d","branch":"main"}}}`,
	}
	invalid := []string{
		`[]`,
		`{"unknown":true}`,
		`{"name":"study"}`,
		`{"directories":"work"}`,
		`{"directories":["../work"]}`,
		`{"directories":["a//b"]}`,
		`{"directories":["a/."]}`,
		`{"directories":[".git/objects"]}`,
		`{"directories":[".Spaces"]}`,
		`{"directories":["line\nbreak"]}`,
		`{"files":{"/bad":"x"}}`,
		`{"files":{"notes/Space.json":"x"}}`,
		`{"skills":{"Bad Name":"x"}}`,
		`{"templates":["missing"]}`,
		`{"templates":null}`,
		`{"migrations":[[]]}`,
		`{"migrations":[[{"from":"old"}]]}`,
		`{"version":1}`,
		`{"version":2,"name":"study"}`,
		`{"version":1,"name":"Study"}`,
		v1 + `"templates":["base"]}`,
		v1 + `"layout":{"notes":".agents/notes"}}`,
		v1 + `"layout":{"Notes":"notes"}}`,
		v1 + `"layout":{"notes":""}}`,
		v1 + `"conventions":{"decisions":{"filename":"{slug}.md"}}}`,
		v1 + `"conventions":{"decisions":{"filename":"{number}-{number}.md"}}}`,
		v1 + `"conventions":{"decisions":{"filename":"{number}.txt"}}}`,
		v1 + `"conventions":{"decisions":{"template":"builtin:other"}}}`,
		v1 + `"conventions":{"decisions":{"template":"./../decision.md"}}}`,
		v1 + `"conventions":{"decisions":{"skill":"./.agents/skills/x"}}}`,
		v1 + `"conventions":{"meetings":{"filename":".md"}}}`,
		v1 + `"conventions":{"meetings":{"filename":"{number}.md"}}}`,
		v1 + `"conventions":{"meetings":{"filename":"a/{slug}.md"}}}`,
		v1 + `"skills":{"spaces-cli":{"source":"./skills/cli"}}}`,
		v1 + `"skills":{"coach":{"source":"https://example.org/kit.git"}}}`,
		v1 + `"skills":{"coach":{"source":"https://example.org/kit.git","ref":"main"}}}`,
		v1 + `"skills":{"coach":{"source":"./kit","ref":"` + pin + `"}}}`,
		v1 + `"repos":{"a":{"url":"https://example.org/a.git"}}}`,
		v1 + `"repos":{"a":{"url":"https://me:secret@example.org/a.git","branch":"main"}}}`,
		v1 + `"repos":{"a":{"url":"http://example.org/a.git","branch":"main"}}}`,
		v1 + `"repos":{"a":{"url":"file:///srv/a","branch":"HEAD"}}}`,
		v1 + `"repos":{"a":{"url":"file:///srv/a","branch":"-x"}}}`,
		v1 + `"spaces":{"eng":{"name":"eng"}}}`,
		v1 + `"spaces":{"Eng":{}}}`,
		v1 + `"contentTypes":{}}`,
	}
	schema := compileSchema(t)
	check := func(declaration string, want bool) {
		t.Helper()
		_, cliErr := (app.Templates{}).Resolve([]byte(declaration))
		schemaErr := accepts(t, schema, declaration)
		if (cliErr == nil) != want || (schemaErr == nil) != want {
			t.Errorf("%s\nwant valid=%v\nCLI: %v\nschema: %v", declaration, want, cliErr, schemaErr)
		}
	}
	for _, declaration := range valid {
		check(declaration, true)
	}
	for _, declaration := range invalid {
		check(declaration, false)
	}
}

func TestSchemaAcceptsTheDocumentedVersion1Example(t *testing.T) {
	doc, err := os.ReadFile("../../docs/declaration.md")
	if err != nil {
		t.Skip("documentation is not part of the packaged source")
	}
	schema := compileSchema(t)
	examples := 0
	for i, block := range strings.Split(string(doc), "```json\n") {
		if i == 0 {
			continue
		}
		example, _, _ := strings.Cut(block, "```")
		examples++
		if err := accepts(t, schema, example); err != nil {
			t.Errorf("%s\n%v", example, err)
		}
	}
	if examples == 0 {
		t.Fatal("found no documented examples")
	}
}
