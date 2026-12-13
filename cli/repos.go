package main

import (
	"fmt"
	"github.com/itzcull/spaces/internal/resource"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/app"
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

func (o execution) repoEdit(root string, m manifest) error {
	arg := o.Argument
	if o.Command == "repo remove" {
		return o.editDeclaration(m, "repos", arg, nil)
	}
	if !remoteOK(arg) {
		return fmt.Errorf("expected Git URL without credentials")
	}
	r := repository{URL: arg, Branch: o.Branch}
	if r.Branch == "" {
		branch, err := o.Sources.DefaultBranch(root, arg)
		if err != nil {
			return err
		}
		r.Branch = branch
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

func (o execution) previewRepositories(root string, c *config) (bool, error) {
	findings, err := app.PlanRepositories(c.declaredCheckouts(), o.Sources.Checkouts(root))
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
		if o.Command == "plan" && finding.Action != "" {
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

func (o execution) listRepositories(c *config) {
	for _, name := range sortedKeys(c.Repos) {
		p := c.checkout(name)
		if o.DirectoriesOnly {
			p.Status = "deferred"
			o.emit(p)
			continue
		}
		o.emit(p)
	}
}

func (o execution) preflightRepositories(root string, c *config) error {
	_, err := app.PreflightRepositories(c.declaredCheckouts(), o.Sources.Checkouts(root))
	return err
}

func (o execution) syncRepositories(root string, c *config) error {
	if o.DirectoriesOnly {
		o.listRepositories(c)
		return nil
	}
	results, err := app.SyncRepositories(c.declaredCheckouts(), o.Sources.Checkouts(root))
	for _, result := range results {
		p := c.checkout(result.Name)
		p.Status, p.ConflictPath = result.Status, result.ConflictPath
		p.Tracked, p.Untracked = result.Tracked, result.Untracked
		p.Before, p.After, p.Skipped = result.Before, result.After, result.Skipped
		if result.CreatedParent || p.Status == "cloned" || p.Status == "advanced" {
			o.out.Changed = true
		}
		if result.CreatedParent && (p.Status == "failed" || o.Command == "repo sync") {
			change{path: filepath.Dir(p.Path), status: "created"}.report(root, manifest{}, o)
		}
		o.reportCheckout(p)
	}
	return err
}

func (o execution) reportCheckout(p checkout) {
	if p.Status == "clean" && o.Command != "repo status" && o.Command != "repo sync" {
		return
	}
	o.emit(p)
}
