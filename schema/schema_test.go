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
	const base = v1 + `"root":"home","types":{"home":{"kind":"folder","accepts":[]}`
	const file = base + `,"note":{"kind":"file",`
	const note = file + `"extensions":["md"],"name":"example",`
	const named = v1 + `"namingRules":{"slug":"[a-z]+"},"root":"home","types":{`
	const environment = base + `},"environment":`
	valid := []string{
		environment + `{}}`,
		environment + `{"_local2":"","Root":"${SPACE_ROOT}/field notes"}}`,
		file + `"extensions":["md"],"name":"["}}}`,
		named + `"home":{"kind":"folder","namingRule":{"$ref":"#/namingRules/slug"},"accepts":["note"]},"note":{"kind":"file","namingRule":{"$ref":"#/namingRules/slug"},"extensions":["md"]}}}`,
		base + `}}`,
		v1 + `"root":"home","types":{"home":{"kind":"folder","namingRule":"[a-z]+"}}}`,
		v1 + `"description":"Example","root":"home","types":{"home":{"kind":"folder","requires":{"My Work":"reports"}},"reports":{"kind":"folder","accepts":["data","reports"]},"data":{"kind":"file","extensions":["csv","tar.gz"],"name":"report"}},"exclude":["tmp/archive","draft.md"]}`,
		note + `"requires":{"fields":["source"],"sections":["Title","Notes"]},"templates":{"daily":{"source":"templates/note.md","filename":"{date}-{number}-{slug}"}}}}}`,
	}
	invalid := []string{
		base + `},"patterns":{}}`,
		base + `,"x":{"kind":"folder","pattern":"slug"}}}`,
		named + `"home":{"kind":"folder","namingRule":{"$ref":"#/namingRules/slug"},"name":"study"}}}`,
		named + `"home":{"kind":"folder"},"note":{"kind":"file","extensions":["md"],"namingRule":{"$ref":"#/namingRules/slug"},"name":"study"}}}`,
		named + `"home":{"kind":"folder","namingRule":""}}}`,
		base + `},"namingRules":{"Bad":"[a-z]+"}}`,
		base + `},"namingRules":{"slug":""}}`,
		base + `},"namingRules":{"slug":"["}}`,
		base + `},"namingRules":{"slug":{"$ref":"#/namingRules/other"}}}`,
		`[]`, `{}`, `{"version":1,"name":"study","folders":{}}`,
		strings.Replace(base, "version\":1", "version\":2", 1) + `}}`, strings.Replace(base, "study", "Study", 1) + `}}`,
		base + `},"unknown":true}`, base + `,"Notes":{"kind":"folder"}}}`,
		base + `,"x":{"kind":"folder","extensions":["md"]}}}`,
		base + `,"x":{"kind":"folder","accepts":["home","home"]}}}`,
		base + `,"x":{"kind":"folder","requires":{"a/b":"home"}}}}`,
		base + `,"x":{"kind":"folder","requires":{"a":["home"]}}}}`,
		base + `,"x":{"kind":"folder","requires":null}}}`,
		base + `,"x":{"kind":"unknown"}}}`, base + `,"x":{"extensions":["md"]}}}`,
		base + `},"exclude":["tmp","tmp"]}`,
		file + `"extensions":[]}}}`, file + `"extensions":[".txt"]}}}`, file + `"extensions":["md","md"]}}}`,
		file + `"extensions":["md"],"name":""}}}`, note + `"accepts":[]}}}`,
		file + `"extensions":["pdf"],"requires":{"fields":["source"]}}}}`,
		note + `"requires":{}}}}`, note + `"requires":{"fields":[]}}}}`, note + `"requires":{"sections":["a","a"]}}}}`,
		note + `"requires":{"Fields":["Title"]}}}}`,
		note + `"requires":{"fields":[],"sections":["Title"]}}}}`,
		note + `"templates":{}}}}`,
		note + `"templates":{"daily":{"source":"../note","filename":"x"}}}}}`,
		note + `"templates":{"daily":{"source":"note","filename":"{unknown}"}}}}}`,
		note + `"templates":{"daily":{"source":"note","filename":"a/{slug}"}}}}}`,
	}
	for _, settings := range []string{
		`null`, `[]`, `"text"`, `{"":""}`, `{"1A":""}`, `{"A-B":""}`, `{"A\n":""}`,
		`{"SPACE_NAME":"other"}`, `{"SPACE_ROOT":"."}`, `{"HOME":"."}`,
		`{"A":null}`, `{"A":true}`, `{"A":3}`, `{"A":[]}`, `{"A":{}}`, `{"A":"a\u0000b"}`,
	} {
		invalid = append(invalid, environment+settings+`}`)
	}
	for _, rule := range []string{
		`"["`, `null`, `[]`, `42`, `{}`, `{"$ref":1}`, `{"$ref":"slug"}`,
		`{"$ref":"#/types/slug"}`, `{"$ref":"#/namingRules/"}`,
		`{"$ref":"#/namingRules/slug/x"}`, `{"$ref":"https://example.org/slug"}`,
		`{"$ref":"#/namingRules/slug","extra":true}`, `{"$REF":"#/namingRules/slug"}`,
	} {
		invalid = append(invalid, named+`"home":{"kind":"folder","namingRule":`+rule+`}}}`)
	}
	for _, p := range []string{"", "/outside", "a//b", "a/.", "../out", ".git/objects", "a/.Spaces", "a/SPACES.JSON", "a/", `a\\b`, "C:/temp", `a\nb`} {
		invalid = append(invalid, base+`,"docs":{"kind":"folder","requires":{"`+p+`":"home"}}}}`, base+`},"exclude":["`+p+`"]}`)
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
	for _, path := range []string{"../docs/declaration.md", "../adrs/ADR-0007-explicit-naming-rule-references.md"} {
		doc, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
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
}
