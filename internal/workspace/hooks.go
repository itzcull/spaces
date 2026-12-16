package workspace

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/itzcull/spaces/internal/app"
)

const preCommitHook = `#!/bin/sh
# Managed by spaces hooks install
exec spaces check --recursive
`

func preCommitPath(root string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir", "--git-path", "hooks")
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("expected a Git working tree at %s: %w", root, err)
	}
	paths := strings.Split(strings.TrimSuffix(string(output), "\n"), "\n")
	gitDir := filepath.Join(root, ".git")
	if len(paths) != 3 || paths[0] != root || paths[1] != gitDir {
		return "", fmt.Errorf("run this command at the root of the main Git working tree: %s", root)
	}
	hooks := filepath.Join(gitDir, "hooks")
	if paths[2] != hooks {
		return "", errors.New("refusing a custom or linked Git hooks directory; add 'spaces check --recursive' to your pre-commit hook")
	}
	return filepath.Join(hooks, "pre-commit"), nil
}

func installedHook(root string) (string, bool, error) {
	path, err := preCommitPath(root)
	if err != nil {
		return "", false, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return path, false, nil
	}
	if err != nil {
		return "", false, err
	}
	if info.Mode().IsRegular() && info.Size() == int64(len(preCommitHook)) {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", false, err
		}
		if string(data) == preCommitHook && info.Mode().Perm()&0100 != 0 {
			return path, true, nil
		}
	}
	return "", false, fmt.Errorf("%w; the pre-commit hook differs from the Spaces hook. Review it manually", &app.PathConflict{Path: path})
}

func (Local) InstallPreCommit(root string) (changed bool, err error) {
	path, installed, err := installedHook(root)
	if err != nil || installed {
		return false, err
	}
	dir := filepath.Dir(path)
	if err := os.Mkdir(dir, 0755); err != nil && !errors.Is(err, os.ErrExist) {
		return false, err
	}
	// Publish a complete executable without replacing a hook installed concurrently.
	file, err := os.CreateTemp(dir, ".spaces-*")
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, os.Remove(file.Name())) }()
	if _, err = file.WriteString(preCommitHook); err == nil {
		err = file.Chmod(0755)
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return false, err
	}
	if err := os.Link(file.Name(), path); err != nil {
		return false, err
	}
	return true, nil
}

func (Local) UninstallPreCommit(root string) (bool, error) {
	path, installed, err := installedHook(root)
	if err != nil || !installed {
		return false, err
	}
	err = os.Remove(path)
	return err == nil, err
}
