package tests_test

import (
	"os"
	"strings"
	"testing"
)

const hook = ".git/hooks/pre-commit"

func gitProject(t *testing.T) session {
	t.Helper()
	s := start(t)
	// A developer may run go test from a Git hook with its own index and worktree.
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, "")
			must(t, os.Unsetenv(name))
		}
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	must(t, os.Mkdir("project space", 0755))
	t.Chdir("project space")
	execute(t, 0, "git", "init", "-q", "--template=")
	execute(t, 0, "git", "config", "user.name", "Test")
	execute(t, 0, "git", "config", "user.email", "test@example.invalid")
	return s
}

func TestInstallAndUninstallPreserveCustomEditedAndLinkedHooks(t *testing.T) {
	s := gitProject(t)
	write(t, "spaces.json", study)
	write(t, hook, "custom check")
	for _, action := range []string{"install", "uninstall"} {
		s.run(2, "hooks", action)
		if read(t, hook) != "custom check" {
			t.Fatalf("%s replaced a custom hook", action)
		}
	}
	must(t, os.Remove(hook))
	s.run(0, "hooks", "install")
	edited := read(t, hook) + "# local change\n"
	write(t, hook, edited)
	if got := s.json(2, "hooks", "uninstall"); got.ErrorCode != "resource_conflict" || read(t, hook) != edited {
		t.Fatalf("edited hook: %+v", got)
	}
	target := s.base + "/user-hook"
	must(t, os.Rename(hook, target))
	must(t, os.Symlink(target, hook))
	s.run(2, "hooks", "install")
	s.run(2, "hooks", "uninstall")
	if path, err := os.Readlink(hook); err != nil || path != target || read(t, target) != edited {
		t.Fatalf("changed link or target: %q, %v", path, err)
	}
}

func TestInstallationNeverWritesToCustomOrLinkedHookDirectories(t *testing.T) {
	s := gitProject(t)
	write(t, "spaces.json", study)
	shared := s.base + "/shared"
	execute(t, 0, "git", "config", "core.hooksPath", shared)
	s.run(2, "hooks", "install")
	absent(t, shared, hook)
	execute(t, 0, "git", "config", "--unset", "core.hooksPath")
	must(t, os.Mkdir(shared, 0755))
	must(t, os.Symlink(shared, ".git/hooks"))
	s.run(2, "hooks", "install")
	absent(t, shared+"/pre-commit")
}

func TestHookOwnershipRequiresBothOriginalContentAndExecutePermission(t *testing.T) {
	s := gitProject(t)
	write(t, "spaces.json", study)
	contains(t, s.run(0, "hooks", "install").out, "Installed")
	contains(t, s.run(0, "hooks", "install").out, "already installed")
	original := read(t, hook)
	must(t, os.Chmod(hook, 0644))
	s.run(2, "hooks", "install")
	s.run(2, "hooks", "uninstall")
	if read(t, hook) != original {
		t.Fatal("changed disabled hook")
	}
	must(t, os.Chmod(hook, 0755))
	edited := strings.Replace(original, "check", "audit", 1)
	write(t, hook, edited)
	s.run(2, "hooks", "install")
	s.run(2, "hooks", "uninstall")
	if read(t, hook) != edited {
		t.Fatal("removed a same-length edit")
	}
	write(t, hook, original)
	contains(t, s.run(0, "hooks", "uninstall").out, "Removed")
	contains(t, s.run(0, "hooks", "uninstall").out, "No Spaces")
}

func TestLinkedWorktreeCannotManageTheSharedHook(t *testing.T) {
	s := gitProject(t)
	write(t, "spaces.json", study)
	execute(t, 0, "git", "add", "spaces.json")
	execute(t, 0, "git", "commit", "-qm", "baseline")
	execute(t, 0, "git", "worktree", "add", "-q", "--detach", "../linked")
	s.run(2, "hooks", "install", "../linked")
	absent(t, hook)
	s.run(0, "hooks", "install")
	original := read(t, hook)
	s.run(2, "hooks", "uninstall", "../linked")
	if read(t, hook) != original {
		t.Fatal("changed the shared hook")
	}
}
