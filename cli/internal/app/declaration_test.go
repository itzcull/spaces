package app_test

import (
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

func TestDeclarationRejectsAmbiguousOrUnusableRules(t *testing.T) {
	for _, test := range []struct{ fields, reason string }{
		{`"folders":{"notes":{"path":".","accepts":["article"]}}`, "unknown content type"},
		{`"folders":{"a":{"path":"data","accepts":[]},"b":{"path":"data","accepts":[]}}`, "same path"},
		{`"folders":{"a":{"path":"Café","accepts":[]},"b":{"path":"CAFE\u0301","accepts":[]}}`, "same path"},
		{`"folders":{},"contentTypes":{"article":{"extensions":["md"],"name":"(?=x)"}}`, "contentTypes.article"},
		{`"folders":{},"folders":{}`, "duplicate key"},
	} {
		_, err := app.Resolve([]byte(`{"version":1,"name":"study",` + test.fields + "}"))
		if err == nil || !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: want %q, got %v", test.fields, test.reason, err)
		}
	}
}
