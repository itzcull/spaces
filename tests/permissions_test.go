package tests_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/itzcull/spaces/internal/app"
)

const limitedFolders = `{"version":1,"name":"study","root":"home","exclude":["ignored"],"types":{
	"home":{"kind":"folder","maxMode":"0750","requires":{"Notes":"private"},"accepts":["project"]},
	"private":{"kind":"folder","maxMode":"0700"},
	"project":{"kind":"folder","maxMode":"0700","accepts":[]}}}`

func TestFolderModeLimitsReportOnlyExcessBitsAndNeverChangeAccess(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", limitedFolders)
	write(t, "study/child/spaces.json", study)
	must(t, os.Symlink(filepath.Join(s.base, "study/child"), "study/link"))
	s.run(0, "sync", "study")
	for path, mode := range map[string]fs.FileMode{"study": 0750, "study/Notes": 0500, "study/accepted": 0700, "study/child": 0777, "study/ignored": 0777} {
		must(t, os.MkdirAll(path, 0755))
		must(t, os.Chmod(path, mode))
	}
	s.run(0, "check", "study")
	s.run(0, "doctor", "study")
	type access struct {
		mode     fs.FileMode
		uid, gid uint32
	}
	observe := func(path string) access {
		t.Helper()
		info, err := os.Lstat(path)
		must(t, err)
		stat := info.Sys().(*syscall.Stat_t)
		return access{info.Mode().Perm(), stat.Uid, stat.Gid}
	}
	before := map[string]access{}
	for path, mode := range map[string]fs.FileMode{"study": 0751, "study/Notes": 0501, "study/accepted": 0710} {
		must(t, os.Chmod(path, mode))
		before[path] = observe(path)
	}
	for _, cmd := range []string{"check", "doctor"} {
		r := s.json(1, cmd, "study")
		if len(r.Items) != 3 {
			t.Fatalf("%s: expected three permission findings: %+v", cmd, r.Items)
		}
		want := map[string]struct{ limit, observed string }{
			".": {"0750", "0751"}, "Notes": {"0700", "0501"}, "accepted": {"0700", "0710"},
		}
		for _, item := range r.Items {
			path, _ := item["path"].(string)
			modes, ok := want[path]
			if !ok || item["reason"] != "excess_permissions" || item["expected"] != modes.limit || item["observed"] != modes.observed {
				t.Fatalf("%s: unexpected permission finding: %+v", cmd, item)
			}
			delete(want, path)
		}
		contains(t, s.run(1, cmd, "study").out, "Notes", "0700", "0501", "0750", "0751", "accepted", "0710")
	}
	s.run(0, "sync", "study")
	for path, prior := range before {
		if observe(path) != prior {
			t.Errorf("changed permissions or ownership at %s", path)
		}
	}
}

func TestRequiredFolderLimitsTakePrecedenceOverAcceptedFolders(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", `{"version":1,"name":"study","root":"home","types":{
		"home":{"kind":"folder","requires":{"Notes":"private"},"accepts":["plain"]},
		"private":{"kind":"folder","maxMode":"0700"},"plain":{"kind":"folder"}}}`)
	must(t, os.Mkdir("study/notes", 0755))
	must(t, os.Chmod("study/notes", 0755))
	if _, err := os.Stat("study/Notes"); os.IsNotExist(err) {
		// On a case-sensitive volume these are two different folders.
		must(t, os.Mkdir("study/Notes", 0700))
		s.run(0, "check", "study")
		s.run(0, "doctor", "study")
		return
	}
	for _, cmd := range []string{"check", "doctor"} {
		contains(t, s.run(1, cmd, "study").out, "0700", "0755")
	}
}

func TestFolderModeWarningsRemainVisibleDuringLayoutReview(t *testing.T) {
	s := start(t)
	write(t, "input", limitedFolders)
	s.run(0, "init", "study", "--config", "input")
	must(t, os.Chmod("study", 0755))
	write(t, "study/spaces.json", strings.Replace(limitedFolders, "Notes", "Logs", 1))

	contains(t, s.run(1, "check", "study").out, "ambiguous", "0750", "0755")
	contains(t, s.run(1, "doctor", "study").out, "pending layout change", "0750", "0755")
	folders(t, "study/Notes")
	absent(t, "study/Logs")
}

type inaccessibleFolder struct{ app.Files }

func (files inaccessibleFolder) Lookup(path string) (fs.FileInfo, error) {
	if filepath.Base(path) == "Notes" {
		return nil, fs.ErrPermission
	}
	return files.Files.Lookup(path)
}

func TestFolderModeObservationFailureIsNotAMatch(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", limitedFolders)
	must(t, os.Mkdir("study/Notes", 0700))
	s.service.Files = inaccessibleFolder{s.service.Files}
	for _, cmd := range []string{"check", "doctor"} {
		contains(t, s.json(2, cmd, "study").Error, "Notes", "permission denied")
	}
}
