package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/git"
)

func validBranch(b string) bool {
	if b == "" || b == "HEAD" || strings.HasPrefix(b, "-") || strings.HasSuffix(b, ".") || strings.Contains(b, "..") || strings.Contains(b, "@{") || strings.ContainsAny(b, " ~^:?*[\\\x7f") {
		return false
	}
	for _, part := range strings.Split(b, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return safePath(b)
}

func (o options) repoEdit(root string, m manifest) error {
	arg := o.args[0]
	if o.command == "repo remove" {
		return o.editDeclaration(m, "repos", arg, nil)
	}
	if !remoteOK(arg) {
		return fmt.Errorf("expected Git URL without credentials")
	}
	r := repository{URL: arg, Branch: o.branch}
	if r.Branch == "" {
		refs, err := git.Run(root, "ls-remote", "--symref", arg, "HEAD")
		if err != nil {
			return err
		}
		ref, _, ok := strings.Cut(refs, "\tHEAD")
		if !ok || !strings.HasPrefix(ref, "ref: refs/heads/") {
			return fmt.Errorf("cannot resolve default branch; use --branch")
		}
		r.Branch = strings.TrimPrefix(ref, "ref: refs/heads/")
	}
	for name, other := range m.Config.Repos {
		if name != remoteName(arg) && other.URL == r.URL && other.Branch == r.Branch {
			return fmt.Errorf("repository already declared as %s", name)
		}
	}
	return o.editDeclaration(m, "repos", remoteName(arg), r)
}

type checkout struct {
	Tracked   bool `json:"tracked,omitempty"`
	Untracked bool `json:"untracked,omitempty"`
	repository
	createdParent  bool
	ConflictPath   string `json:"conflictPath,omitempty"`
	Name           string `json:"name"`
	Path           string `json:"path"`
	Status         string `json:"status,omitempty"`
	MayFastForward bool   `json:"mayFastForward,omitempty"`
	Skipped        bool   `json:"skipped,omitempty"`
	Before         string `json:"before,omitempty"`
	After          string `json:"after,omitempty"`
}

func (p checkout) target() app.Checkout {
	return app.Checkout{Path: p.Path, URL: p.URL, Branch: p.Branch}
}

func (p *checkout) status(root string) string {
	observed := (git.Checkouts{Root: root}).Status(p.target())
	p.Tracked, p.Untracked = observed.Tracked, observed.Untracked
	return observed.Status
}

func (p checkout) conflict() error {
	if strings.EqualFold(p.ConflictPath, "space.json") {
		return fail(childConflict, "%s contains %s at the target revision; manage it as a separate space", p.Path, p.ConflictPath)
	}
	if p.ConflictPath != "" {
		return &ignoredFileConflict{p.Path, p.ConflictPath}
	}
	return nil
}

func (p *checkout) sync(root string) (string, error) {
	current := p.status(root)
	dest := filepath.Join(root, p.Path)
	switch current {
	case "missing":
		parent := filepath.Dir(dest)
		if _, err := os.Lstat(parent); os.IsNotExist(err) {
			if err := os.MkdirAll(parent, os.ModePerm); err != nil {
				return "", err
			}
			p.createdParent = true
		}
		stage, err := os.MkdirTemp(parent, ".clone-*")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(stage)
		if _, err = git.Run(stage, "clone", "--no-local", "--branch", p.Branch, "--", p.URL, "."); err != nil {
			return "", fail(repoClone, "cannot clone branch %s; check the branch and remote: %w", p.Branch, err)
		}
		if b, err := git.Run(stage, "symbolic-ref", "--short", "HEAD"); err != nil || b != p.Branch {
			return "", fmt.Errorf("not a branch: %s", p.Branch)
		}
		if marker, err := git.SpaceMarker(stage, "HEAD"); err != nil {
			return "", err
		} else if marker != "" {
			return "", fail(repoClone, "checkout contains a space declaration; register it as a separate space")
		}
		return "cloned", moveExclusive(stage, dest)
	case "clean", "behind", "unknown":
		ref := "refs/heads/" + p.Branch + ":refs/remotes/origin/" + p.Branch
		if _, err := git.Run(dest, "fetch", "--no-tags", "origin", ref); err != nil {
			return "", fail(repoFetch, "cannot fetch %s; check access to origin and the configured branch: %w", p.Path, err)
		}
		current = p.status(root)
		if current == "behind" {
			before, err := git.Run(dest, "rev-parse", "--verify", "HEAD")
			if err != nil {
				return "", err
			}
			after, err := git.Run(dest, "rev-parse", "--verify", "refs/remotes/origin/"+p.Branch)
			if err != nil {
				return "", err
			}
			p.ConflictPath, err = git.UpdateConflict(dest, after)
			if err != nil {
				return "", err
			}
			if err := p.conflict(); err != nil {
				return "", err
			}
			if _, err := git.Run(dest, "merge", "--ff-only", "--no-overwrite-ignore", after); err != nil {
				return "", err
			}
			p.Before, p.After = before, after
			return "advanced", nil
		}
	}
	return current, nil
}

func (o options) previewRepositories(root string, c *config) (bool, error) {
	declared := make(map[string]app.Checkout, len(c.Repos))
	for name := range c.Repos {
		declared[name] = c.checkout(name).target()
	}
	findings, err := app.PlanRepositories(declared, git.Checkouts{Root: root})
	if err != nil {
		o.out.Phase = "preflight"
		return true, err
	}
	drift := false
	for _, finding := range findings {
		drift = drift || finding.Drift
		p := checkout{
			repository: c.Repos[finding.Name], Name: finding.Name, Path: finding.Path,
			Status: finding.Status, ConflictPath: finding.ConflictPath,
			Tracked: finding.Tracked, Untracked: finding.Untracked,
		}
		if o.command == "plan" && finding.Action != "" {
			p.Status = finding.Action
			p.MayFastForward = finding.MayFastForward
		}
		o.reportCheckout(p)
	}
	return drift, nil
}

func (c *config) checkout(name string) checkout {
	return checkout{repository: c.Repos[name], Name: name, Path: filepath.Join(c.Layout["repos"], name)}
}

func (o options) listRepositories(c *config) {
	for _, name := range sortedKeys(c.Repos) {
		p := c.checkout(name)
		if o.directoriesOnly {
			p.Status = "deferred"
			o.emit(p, "deferred "+p.Path+" (repository not checked)")
			continue
		}
		o.emit(p, strings.Join([]string{name, p.Path, p.URL, p.Branch, p.Description, p.Purpose}, " "))
	}
}

func (o options) preflightRepositories(root string, c *config) ([]checkout, error) {
	if c == nil {
		return nil, nil
	}
	var plan []checkout
	for _, name := range sortedKeys(c.Repos) {
		p := c.checkout(name)
		observed, err := (git.Checkouts{Root: root}).Inspect(p.target())
		p.Status, p.ConflictPath = observed.Status, observed.ConflictPath
		p.Tracked, p.Untracked = observed.Tracked, observed.Untracked
		if err == nil {
			err = p.conflict()
		}
		if err != nil {
			o.out.Phase = "preflight"
			return nil, err
		}
		switch p.Status {
		case "occupied", "unsafe", "wrong-remote", "inaccessible":
			return nil, fmt.Errorf("refusing %s checkout: %s", p.Status, p.Path)
		}
		plan = append(plan, p)
	}
	return plan, nil
}

func (o options) syncRepositories(root string, c *config) error {
	if o.directoriesOnly {
		o.listRepositories(c)
		return nil
	}
	plan, err := o.preflightRepositories(root, c)
	if err != nil {
		return err
	}
	for i, p := range plan {
		result, err := p.sync(root)
		if result == "advanced" || result == "cloned" && err == nil || p.createdParent {
			o.out.changed = true
		}
		if p.createdParent && (err != nil || o.command == "repo sync") {
			change{path: filepath.Dir(p.Path), status: "created"}.report(root, manifest{}, o)
		}
		if err != nil {
			p.Status = "failed"
			o.emit(p, "failed "+p.Path)
			for _, later := range plan[i+1:] {
				later.Status = "not_processed"
				o.emit(later, "not processed "+later.Path)
			}
			return fmt.Errorf("%s: %w", p.Path, err)
		}
		p.Status = result
		p.Skipped = result != "advanced" && result != "cloned" && result != "clean"
		o.reportCheckout(p)
	}
	return nil
}

func (o options) reportCheckout(p checkout) {
	if p.Status == "clean" && o.command != "repo status" && o.command != "repo sync" {
		return
	}
	line := p.Status + " " + p.Path
	switch {
	case p.Status == "dirty":
		if p.Tracked {
			line += " (tracked)"
		}
		if p.Untracked {
			line += " (untracked)"
		}
		if p.Skipped {
			line += " (skipped)"
		}
	case strings.EqualFold(p.ConflictPath, "space.json"):
		line += " (incoming space declaration; manage separately)"
	case p.ConflictPath != "":
		line += fmt.Sprintf(" (preserve ignored file %q before retrying)", p.ConflictPath)
	case p.MayFastForward:
		line += " (offline preview; sync may fast-forward)"
	case p.Skipped:
		line += " (skipped)"
	case p.Status == "advanced":
		line += " " + p.Before + " -> " + p.After
	}
	o.emit(p, line)
}
