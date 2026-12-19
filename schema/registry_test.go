package schema_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestPublishedRegistry(t *testing.T) {
	for schemaName, pattern := range map[string]string{
		"registry.schema.json": "../registry/registry.json",
		"space.schema.json":    "../registry/spaces/*/spaces.json",
		"bundle.schema.json":   "../registry/types/*/*.json",
	} {
		schema, err := jsonschema.NewCompiler().Compile(schemaName)
		if err != nil {
			t.Fatal(err)
		}
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("no files for %s: %v", pattern, err)
		}
		for _, path := range files {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := accepts(t, schema, string(data)); err != nil {
				t.Errorf("%s: %v", path, err)
			}
		}
	}
}
