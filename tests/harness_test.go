package tests_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/cli"
	"github.com/itzcull/spaces/internal/journal"
	"github.com/itzcull/spaces/internal/workspace"
)

type session struct {
	t       *testing.T
	base    string
	service app.Service
}

func start(t *testing.T) session {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	t.Chdir(base)
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	local := workspace.Local{}
	store := journal.Store{}
	return session{t, base, app.Service{
		Locations: local, Layouts: local, Files: local, Locks: local, Hooks: local,
		Journals: store, Approvals: store, Processes: local, LookupEnv: os.LookupEnv,
	}}
}

type output struct{ out, err string }

func (s session) run(want int, args ...string) output {
	t := s.t
	t.Helper()
	// Run writes to process streams. Keep these tests serial and capture both
	// streams outside the space so that checks never inspect their own output.
	dir := t.TempDir()
	stdout, err := os.Create(filepath.Join(dir, "stdout"))
	must(t, err)
	stderr, err := os.Create(filepath.Join(dir, "stderr"))
	must(t, err)
	originalOut, originalErr := os.Stdout, os.Stderr
	defer func() { os.Stdout, os.Stderr = originalOut, originalErr }()
	os.Stdout, os.Stderr = stdout, stderr
	code := cli.Run(s.service, args, "dev")
	must(t, stdout.Close())
	must(t, stderr.Close())
	result := output{read(t, stdout.Name()), read(t, stderr.Name())}
	if code != want {
		t.Fatalf("spaces %q: exit %d, want %d\nstdout: %s\nstderr: %s", args, code, want, result.out, result.err)
	}
	return result
}

type receipt struct {
	Code                                                     *int
	Root, Source, Error, ErrorCode, Outcome, Phase, Recovery string
	NotProcessed                                             []string
	Retryable                                                bool
	Data                                                     json.RawMessage
	Details                                                  map[string]string
	Items                                                    []map[string]any
}

func (s session) json(code int, args ...string) receipt {
	s.t.Helper()
	return decodeReceipt(s.t, s.run(code, append(args, "--json")...), code)
}

func decodeReceipt(t *testing.T, result output, code int) receipt {
	t.Helper()
	var r receipt
	if err := json.Unmarshal([]byte(result.out), &r); err != nil || r.Code == nil || *r.Code != code {
		t.Fatalf("want one JSON result with code %d: %v\n%+v", code, err, result)
	}
	return r
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, body string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0755))
	must(t, os.WriteFile(path, []byte(body), 0644))
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return string(data)
}

func absent(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("expected %s to be absent, got %v", path, err)
		}
	}
}

func folders(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		info, err := os.Lstat(path)
		must(t, err)
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", path)
		}
	}
}

func contains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("missing %q in %q", part, text)
		}
	}
}

func equalJSON(t *testing.T, got, want string) {
	t.Helper()
	var actual, expected any
	must(t, json.Unmarshal([]byte(got), &actual))
	must(t, json.Unmarshal([]byte(want), &expected))
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %s, want %s", got, want)
	}
}
