package git

import (
	"errors"
	"fmt"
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
	path, err := updateConflict(filepath.Join(c.Root, p.Path), "refs/remotes/origin/"+p.Branch)
	observed.ConflictPath = path
	return observed, err
}

func (c Checkouts) Clone(p app.Checkout) (createdParent bool, err error) {
	dest := filepath.Join(c.Root, p.Path)
	parent := filepath.Dir(dest)
	if _, err := os.Lstat(parent); os.IsNotExist(err) {
		if err := os.MkdirAll(parent, os.ModePerm); err != nil {
			return createdParent, err
		}
		createdParent = true
	}
	stage, err := os.MkdirTemp(parent, ".clone-*")
	if err != nil {
		return createdParent, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(stage))
		}
	}()
	if _, err = Run(stage, "clone", "--no-local", "--branch", p.Branch, "--", p.URL, "."); err != nil {
		return createdParent, &app.CloneError{Cause: fmt.Errorf("cannot clone branch %s; check the branch and remote: %w", p.Branch, err)}
	}
	if b, err := Run(stage, "symbolic-ref", "--short", "HEAD"); err != nil || b != p.Branch {
		return createdParent, fmt.Errorf("not a branch: %s", p.Branch)
	}
	if marker, err := spaceMarker(stage, "HEAD"); err != nil {
		return createdParent, err
	} else if marker != "" {
		return createdParent, &app.CloneError{Cause: fmt.Errorf("checkout contains a space declaration; register it as a separate space")}
	}
	return createdParent, workspace.MoveExclusive(stage, dest)
}

func spaceMarker(dir, target string) (string, error) {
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

func (c Checkouts) Fetch(p app.Checkout) error {
	ref := "refs/heads/" + p.Branch + ":refs/remotes/origin/" + p.Branch
	_, err := Run(filepath.Join(c.Root, p.Path), "fetch", "--no-tags", "origin", ref)
	return err
}

func (c Checkouts) FastForward(p app.Checkout) (string, string, error) {
	dir := filepath.Join(c.Root, p.Path)
	before, err := Run(dir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", "", err
	}
	after, err := Run(dir, "rev-parse", "--verify", "refs/remotes/origin/"+p.Branch)
	if err != nil {
		return "", "", err
	}
	conflict, err := updateConflict(dir, after)
	if err != nil {
		return "", "", err
	}
	if conflict != "" {
		return "", "", &app.UpdateConflict{Path: p.Path, ConflictPath: conflict}
	}
	if _, err := Run(dir, "merge", "--ff-only", "--no-overwrite-ignore", after); err != nil {
		return "", "", err
	}
	return before, after, nil
}

func updateConflict(dir, target string) (string, error) {
	marker, err := spaceMarker(dir, target)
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
