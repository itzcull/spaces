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
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	schema, err := compiler.Compile("space.schema.json")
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
	const note = v1 + `"folders":{},"contentTypes":{"note":{"extensions":["md"],"name":"[a-z]+",`
	valid := []string{
		v1 + `"folders":{}}`,
		v1 + `"description":"Example","folders":{"root":{"path":".","accepts":[]},"reports":{"path":"My Work","accepts":["data"],"subfolders":true},"daily":{"path":"My Work/Today","accepts":["data"]}},"contentTypes":{"data":{"extensions":["csv","tar.gz"],"name":"\\d+"}},"exclude":["tmp/archive","draft.md"]}`,
		note + `"requires":{"fields":["source"],"sections":["Title","Notes"]},"templates":{"daily":{"source":"templates/note.md","filename":"{date}-{number}-{slug}"}}}}}`,
	}
	invalid := []string{
		`[]`, `{}`, `{"version":1,"name":"study"}`, `{"version":2,"name":"study","folders":{}}`, `{"version":1,"name":"Study","folders":{}}`,
		v1 + `"folders":null}`, v1 + `"folders":{},"unknown":true}`,
		v1 + `"folders":{"Notes":{"path":"notes","accepts":[]}}}`,
		v1 + `"folders":{"notes":{"path":"notes"}}}`,
		v1 + `"folders":{"notes":{"accepts":[]}}}`,
		v1 + `"folders":{"notes":{"path":"notes","accepts":[],"subfolders":"yes"}}}`,
		v1 + `"folders":{"notes":{"path":".","accepts":["note","note"]}},"contentTypes":{"note":{"name":"x","extensions":["md"]}}}`,
		v1 + `"folders":{},"exclude":["tmp","tmp"]}`,
		v1 + `"folders":{},"contentTypes":{"note":{"extensions":[],"name":"x"}}}`,
		v1 + `"folders":{},"contentTypes":{"note":{"extensions":[".txt"],"name":"x"}}}`,
		v1 + `"folders":{},"contentTypes":{"note":{"extensions":["md","md"],"name":"x"}}}`,
		v1 + `"folders":{},"contentTypes":{"note":{"extensions":["md"],"name":"["}}}`,
		v1 + `"folders":{},"contentTypes":{"note":{"extensions":["pdf"],"name":"x","requires":{"fields":["source"]}}}}`,
		note + `"requires":{}}}}`, note + `"requires":{"fields":[]}}}}`, note + `"requires":{"sections":["a","a"]}}}}`,
		note + `"requires":{"Fields":["Title"]}}}}`,
		note + `"requires":{"fields":[],"sections":["Title"]}}}}`,
		note + `"templates":{}}}}`,
		note + `"templates":{"daily":{"source":"../note","filename":"x"}}}}}`,
		note + `"templates":{"daily":{"source":"note","filename":"{unknown}"}}}}}`,
		note + `"templates":{"daily":{"source":"note","filename":"a/{slug}"}}}}}`,
	}
	for _, p := range []string{"", "/outside", "a//b", "a/.", "../out", ".git/objects", "a/.Spaces", "a/SPACES.JSON", "a/", `a\\b`, "C:/temp", `a\nb`} {
		invalid = append(invalid, v1+`"folders":{"docs":{"path":"`+p+`","accepts":[]}}}`, v1+`"folders":{},"exclude":["`+p+`"]}`)
	}
	schema := compileSchema(t)
	check := func(declaration string, want bool) {
		t.Helper()
		_, cliErr := app.Resolve([]byte(declaration))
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
		if _, err := app.Resolve([]byte(example)); err != nil {
			t.Errorf("%s\n%v", example, err)
		}
		if err := accepts(t, schema, example); err != nil {
			t.Errorf("%s\n%v", example, err)
		}
	}
	if examples == 0 {
		t.Fatal("found no documented examples")
	}
}
