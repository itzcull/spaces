package git

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/resource"
)

type Sources struct{}

func (Sources) Available() bool { _, err := exec.LookPath("git"); return err == nil }

func (Sources) Checkouts(root string) app.CheckoutStore { return Checkouts{Root: root} }

func (Sources) DefaultBranch(root, url string) (string, error) {
	refs, err := Run(root, "ls-remote", "--symref", url, "HEAD")
	if err != nil {
		return "", err
	}
	ref, _, ok := strings.Cut(refs, "\tHEAD")
	if !ok || !strings.HasPrefix(ref, "ref: refs/heads/") {
		return "", fmt.Errorf("cannot resolve default branch; use --branch")
	}
	return strings.TrimPrefix(ref, "ref: refs/heads/"), nil
}

func (Sources) FetchSkill(url, ref, path string) (pin string, files map[string]string, err error) {
	dir, err := os.MkdirTemp("", "spaces-skill-*")
	if err != nil {
		return pin, nil, err
	}
	defer func() {
		err = errors.Join(err, os.RemoveAll(dir))
	}()
	if _, err = Run(dir, "clone", "--bare", "--", url, "."); err != nil {
		return pin, nil, err
	}
	pin, err = Run(dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return pin, nil, err
	}
	tree := pin
	if path != "" {
		tree += ":" + path
	}
	list, err := Run(dir, "ls-tree", "-rz", tree)
	if err != nil {
		return pin, nil, err
	}
	files = map[string]string{}
	for _, entry := range strings.Split(list, "\x00") {
		if entry == "" {
			continue
		}
		meta, path, _ := strings.Cut(entry, "\t")
		parts := strings.Fields(meta)
		if !resource.SafePath(path) || len(parts) != 3 || parts[1] != "blob" || parts[0] == "120000" {
			return pin, nil, fmt.Errorf("invalid Git skill asset %q", path)
		}
		body, err := Run(dir, "cat-file", "blob", parts[2])
		if err != nil {
			return pin, nil, err
		}
		size, err := Run(dir, "cat-file", "-s", parts[2])
		if err != nil {
			return pin, nil, err
		}
		if fmt.Sprint(len(body)) != size {
			body += "\n"
		}
		files[path] = body
	}
	if strings.TrimSpace(files["SKILL.md"]) == "" {
		return pin, nil, fmt.Errorf("missing SKILL.md in Git skill")
	}
	return pin, files, nil
}
