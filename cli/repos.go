package main

import (
	"fmt"
	"github.com/itzcull/spaces/internal/resource"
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
	return resource.SafePath(b)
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
	ConflictPath   string `json:"conflictPath,omitempty"`
	Name           string `json:"name"`
	Path           string `json:"path"`
	Status         string `json:"status,omitempty"`
	MayFastForward bool   `json:"mayFastForward,omitempty"`
	Skipped        bool   `json:"skipped,omitempty"`
	Before         string `json:"before,omitempty"`
	After          string `json:"after,omitempty"`
}

func (c *config) declaredCheckouts() map[string]app.Checkout {
	if c == nil {
		return nil
	}
	declared := make(map[string]app.Checkout, len(c.Repos))
	for name := range c.Repos {
		p := c.checkout(name)
		declared[name] = app.Checkout{Path: p.Path, URL: p.URL, Branch: p.Branch}
	}
	return declared
}

func (o options) previewRepositories(root string, c *config) (bool, error) {
	findings, err := app.PlanRepositories(c.declaredCheckouts(), git.Checkouts{Root: root})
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

func (o options) preflightRepositories(root string, c *config) error {
	_, err := app.PreflightRepositories(c.declaredCheckouts(), git.Checkouts{Root: root})
	return err
}

func (o options) syncRepositories(root string, c *config) error {
	if o.directoriesOnly {
		o.listRepositories(c)
		return nil
	}
	results, err := app.SyncRepositories(c.declaredCheckouts(), git.Checkouts{Root: root})
	for _, result := range results {
		p := c.checkout(result.Name)
		p.Status, p.ConflictPath = result.Status, result.ConflictPath
		p.Tracked, p.Untracked = result.Tracked, result.Untracked
		p.Before, p.After, p.Skipped = result.Before, result.After, result.Skipped
		if result.CreatedParent || p.Status == "cloned" || p.Status == "advanced" {
			o.out.changed = true
		}
		if result.CreatedParent && (p.Status == "failed" || o.command == "repo sync") {
			change{path: filepath.Dir(p.Path), status: "created"}.report(root, manifest{}, o)
		}
		switch p.Status {
		case "failed":
			o.emit(p, "failed "+p.Path)
		case "not_processed":
			o.emit(p, "not processed "+p.Path)
		default:
			o.reportCheckout(p)
		}
	}
	return err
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
