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
	valid := []string{
		`{}`,
		`{"templates":[]}`,
		`{"templates":["base","domain","knowledge","maintenance"],"directories":["work/notes"]}`,
		`{"files":{"guide.md":"text"},"policies":{"work":"xyz"}}`,
		`{"migrations":[[{"from":"old","to":"new"}]]}`,
		`{"version":1,"name":"study"}`,
		v1 + `"description":"","layout":{},"spaces":{"eng":{}}}`,
		v1 + `"layout":{"decisions":"context/decisions","reports":"my reports"}}`,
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
