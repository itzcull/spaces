package app_test

import (
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

func TestDeclarationIdentifiesInvalidNamePatterns(t *testing.T) {
	for _, test := range []struct{ patterns, rule, reason string }{
		{`"slug":"["`, `"name":"study"`, "patterns.slug"},
		{`"slug":""`, `"pattern":"slug"`, "patterns.slug"},
		{`"Bad":"study"`, `"pattern":"Bad"`, "invalid pattern name"},
		{`"slug":"study"`, `"pattern":"missing"`, `types.root: unknown pattern "missing"`},
		{`"slug":"study"`, `"pattern":"slug","name":"study"`, "name and pattern"},
		{`"slug":"lab"`, `"pattern":"slug"`, "does not match root type"},
		{`"slug":"study"`, `"name":"slug"`, "does not match root type"},
	} {
		data := `{"version":1,"name":"study","root":"root","patterns":{` + test.patterns +
			`},"types":{"root":{"kind":"folder",` + test.rule + `}}}`
		_, err := app.Resolve([]byte(data))
		if err == nil || !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: want %q, got %v", data, test.reason, err)
		}
	}
}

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
		{`"root":{"kind":"folder","requires":{"\nnotes":"x"}},"x":{"kind":"folder"}`, "unsafe"},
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

func TestDeclarationsRejectInvalidTextAndMissingRules(t *testing.T) {
	for _, tc := range []struct{ input, reason string }{
		{strings.Replace(emptySpace, `"version":1`, `"version":2`, 1), "version 1"},
		{strings.Replace(emptySpace, `"root":"tree"`, `"root":"missing"`, 1), "folder type"},
		{strings.Replace(emptySpace, "lab", "\xff", 1), "UTF-8"},
		{strings.Replace(emptySpace, `["tree"]`, `["tree",null]`, 1), "accepts.1"},
		{strings.Replace(emptySpace, `["tree"]`, strings.Repeat("[", 40)+strings.Repeat("]", 40), 1), "nesting"},
	} {
		if _, err := app.Resolve([]byte(tc.input)); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("expected %s, got %v", tc.reason, err)
		}
	}
}

func TestRequiredPathsAreBoundedAcrossFolderTypes(t *testing.T) {
	for _, size := range []int{4096, 4097} {
		name := strings.Repeat("a", size-2)
		data := `{"version":1,"name":"study","root":"home","types":{
 "home":{"kind":"folder","requires":{"x":"group"}},
 "group":{"kind":"folder","requires":{"` + name + `":"leaf"}},
 "leaf":{"kind":"folder"}}}`
		_, err := app.Resolve([]byte(data))
		if size == 4096 && err != nil {
			t.Fatal(err)
		}
		if size > 4096 && (err == nil || !strings.Contains(err.Error(), "too large")) {
			t.Fatalf("oversized required path: %v", err)
		}
	}
}
