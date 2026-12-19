package app

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type permissionFiles struct {
	Files
	files fstest.MapFS
}

func (f permissionFiles) Lookup(path string) (fs.FileInfo, error) { return f.files.Stat(path) }

func TestPermissionChecksFailClosedWhenModesCannotBeTrusted(t *testing.T) {
	var o execution
	o.Files = permissionFiles{files: fstest.MapFS{"work": {Mode: 0600}}}
	if _, err := o.folderPermissions("work", ".", "windows"); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("unsupported platform: %v", err)
	}
	m, err := Resolve([]byte(`{"version":1,"name":"work","root":"private","types":{"private":{"kind":"folder","maxMode":"0700"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	o.Command = "check"
	if err := o.inspectContents("work", &m); err == nil || !strings.Contains(err.Error(), "expected a folder") {
		t.Fatalf("root replaced by a file: %v", err)
	}
}
