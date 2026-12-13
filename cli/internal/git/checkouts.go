package git

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/repository"
	"github.com/itzcull/spaces/internal/workspace"
)

type Checkouts struct{ Root string }

func (c Checkouts) Status(p app.Checkout) repository.Observation {
	if _, err := workspace.Checked(c.Root, filepath.Dir(p.Path)); err != nil {
		return repository.Observation{Status: "unsafe"}
	}
	dir := filepath.Join(c.Root, p.Path)
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return repository.Observation{Status: "missing"}
	}
	if err != nil || !info.IsDir() {
		return repository.Observation{Status: "occupied"}
	}
	meta, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil || !meta.IsDir() {
		return repository.Observation{Status: "occupied"}
	}
	if _, err := os.Lstat(filepath.Join(dir, "space.json")); !os.IsNotExist(err) {
		return repository.Observation{Status: "occupied"}
	}
	top, err := Run(dir, "rev-parse", "--show-toplevel")
	if err != nil || filepath.Clean(top) != dir {
		return repository.Observation{Status: "unsafe"}
	}
	url, err := Run(dir, "remote", "get-url", "origin")
	if err != nil || url != p.URL {
		return repository.Observation{Status: "wrong-remote"}
	}
	branch, err := Run(dir, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return repository.Observation{Status: "detached"}
	}
	if branch != p.Branch {
		return repository.Observation{Status: "feature-branch"}
	}
	dirty, err := Run(dir, "--no-optional-locks", "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return repository.Observation{Status: "inaccessible"}
	}
	if dirty != "" {
		observed := repository.Observation{Status: "dirty"}
		for line := range strings.SplitSeq(dirty, "\n") {
			if strings.HasPrefix(line, "?? ") {
				observed.Untracked = true
			} else {
				observed.Tracked = true
			}
		}
		return observed
	}
	counts, err := Run(dir, "rev-list", "--left-right", "--count", "HEAD...refs/remotes/origin/"+p.Branch)
	if err != nil {
		return repository.Observation{Status: "unknown"}
	}
	if counts == "0\t0" {
		return repository.Observation{Status: "clean"}
	}
	if strings.HasPrefix(counts, "0\t") {
		return repository.Observation{Status: "behind"}
	}
	if strings.HasSuffix(counts, "\t0") {
		return repository.Observation{Status: "ahead"}
	}
	return repository.Observation{Status: "diverged"}
}

func (c Checkouts) Inspect(p app.Checkout) (repository.Observation, error) {
	observed := c.Status(p)
	if observed.Status != "behind" {
		return observed, nil
	}
	path, err := UpdateConflict(filepath.Join(c.Root, p.Path), "refs/remotes/origin/"+p.Branch)
	observed.ConflictPath = path
	return observed, err
}

func SpaceMarker(dir, target string) (string, error) {
	names, err := Run(dir, "ls-tree", "-z", "--name-only", target)
	if err != nil {
		return "", err
	}
	for name := range strings.SplitSeq(names, "\x00") {
		if strings.EqualFold(name, "space.json") {
			return name, nil
		}
	}
	return "", nil
}

func UpdateConflict(dir, target string) (string, error) {
	marker, err := SpaceMarker(dir, target)
	if err != nil || marker != "" {
		return marker, err
	}
	return ignoredConflict(dir, target)
}

// Git status omits ignored files. Keep merge --no-overwrite-ignore as the final guard.
func ignoredConflict(dir, target string) (string, error) {
	ignored, err := Run(dir, "ls-files", "-z", "--others", "--ignored", "--exclude-standard")
	if err != nil || ignored == "" {
		return "", err
	}
	incoming, err := Run(dir, "diff", "--name-only", "--no-renames", "--diff-filter=AMT", "-z", "HEAD", target, "--")
	if err != nil {
		return "", err
	}
	paths := map[string]bool{}
	for p := range strings.SplitSeq(incoming, "\x00") {
		if p == "" {
			continue
		}
		paths[p] = true
		for parent := filepath.Dir(p); parent != "."; parent = filepath.Dir(parent) {
			if _, ok := paths[parent]; !ok {
				paths[parent] = false
			}
		}
	}
	for path := range strings.SplitSeq(ignored, "\x00") {
		if _, ok := paths[path]; ok {
			return path, nil
		}
		for parent := filepath.Dir(path); parent != "."; parent = filepath.Dir(parent) {
			if paths[parent] {
				return path, nil
			}
		}
	}
	return "", nil
}
