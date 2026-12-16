package app_test

import (
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

func TestDeclarationRejectsAmbiguousOrUnusableRules(t *testing.T) {
	for _, test := range []struct{ types, reason string }{
		{`"root":{"kind":"file","extensions":["md"]}`, "root"},
		{`"root":{"kind":"folder","accepts":["unknown"]}`, "unknown type"},
		{`"root":{"kind":"folder","requires":{"x":"missing"}}`, "unknown type"},
		{`"root":{"kind":"folder","requires":{"A":"x","a":"x"}},"x":{"kind":"folder"}`, "same path"},
		{`"root":{"kind":"folder","requires":{"Café":"x","CAFE\u0301":"x"}},"x":{"kind":"folder"}`, "same path"},
		{`"root":{"kind":"folder","requires":{"x":"root"}}`, "cycle"},
		{`"root":{"kind":"folder","accepts":["a"]},"a":{"kind":"folder","requires":{"b":"b"}},"b":{"kind":"folder","requires":{"a":"a"}}`, "cycle"},
		{`"root":{"kind":"folder","requires":{"a/b":"root"}}`, "unsafe"},
		{`"root":{"kind":"folder","requires":{"notes":"entry"}},"entry":{"kind":"folder","name":"note"}`, "notes"},
		{`"root":{"kind":"folder","requires":{"README.txt":"index"}},"index":{"kind":"file","extensions":["md"]}`, "README.txt"},
		{`"root":{"kind":"folder","name":"(?=x)"}`, "types.root"},
		{`"root":{"kind":"folder","kind":"file"}`, "duplicate key"},
	} {
		_, err := app.Resolve([]byte(`{"version":1,"name":"study","root":"root","types":{` + test.types + "}}"))
		if err == nil || !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: want %q, got %v", test.types, test.reason, err)
		}
	}
}
