package tests_test

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func execute(t *testing.T, code int, program string, args ...string) output {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if cmd.ProcessState.ExitCode() != code {
		t.Fatalf("%s %q: exit %d, want %d\n%s%s", program, args, cmd.ProcessState.ExitCode(), code, stdout.String(), stderr.String())
	}
	return output{stdout.String(), stderr.String()}
}

func TestExecutable(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "spaces")
	if log, err := exec.Command("go", "build", "-o", bin, "..").CombinedOutput(); err != nil {
		t.Fatalf("build spaces: %v\n%s", err, log)
	}
	t.Run("refuses to open invalid or untrusted spaces", func(t *testing.T) { testRejectedOpen(t, bin) })
	t.Run("opens independent interactive shells", func(t *testing.T) { testOpen(t, bin) })
	t.Run("reports the installed module version", func(t *testing.T) {
		info, err := buildinfo.ReadFile(bin)
		must(t, err)
		version := strings.TrimPrefix(info.Main.Version, "v")
		if version == "(devel)" || version == "" {
			version = "dev"
		}
		want := "spaces " + version
		if got := execute(t, 0, bin, "--version").out; got != want+"\n" {
			t.Fatalf("version: %q, want %q", got, want)
		}
		result := decodeReceipt(t, execute(t, 0, bin, "--version", "--json"), 0)
		equalJSON(t, string(result.Data), `"`+want+`"`)
	})
	t.Run("runs without external programs", func(t *testing.T) {
		s := start(t)
		t.Setenv("PATH", filepath.Join(s.base, "empty"))
		execute(t, 0, bin, "init", "new")
		execute(t, 2, bin, "init", "new")
		entries, err := os.ReadDir("new")
		must(t, err)
		if len(entries) != 2 || entries[0].Name() != ".spaces" || entries[1].Name() != "spaces.json" {
			t.Fatalf("new space: %v", entries)
		}
		equalJSON(t, read(t, "new/spaces.json"), `{"version":1,"name":"new","root":"root","types":{"root":{"kind":"folder","accepts":[]}}}`)
		write(t, "new/.agents/skills/local/SKILL.md", "original")
		execute(t, 0, bin, "sync", "new")
		if read(t, "new/.agents/skills/local/SKILL.md") != "original" {
			t.Fatal("sync changed a local skill")
		}
		write(t, "study/spaces.json", study)
		t.Chdir("study")
		contains(t, execute(t, 0, bin, "plan").out, "mkdir Notes")
		execute(t, 0, bin, "config", "validate", "--config", s.base+"/study/spaces.json")
		decodeReceipt(t, execute(t, 1, bin, "check", "--json"), 1)
		execute(t, 0, bin, "sync")
		execute(t, 0, bin, "check")
	})
	t.Run("reports a busy checkout instead of waiting", func(t *testing.T) {
		start(t)
		write(t, "study/spaces.json", study)
		dir, err := os.Open("study")
		must(t, err)
		defer func() { must(t, dir.Close()) }()
		must(t, unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB))
		result := decodeReceipt(t, execute(t, 2, bin, "sync", "study", "--json"), 2)
		if result.ErrorCode != "lock_busy" || !result.Retryable {
			t.Fatalf("busy checkout: %+v", result)
		}
		absent(t, "study/Notes")
	})
	t.Run("Git checks nested working tree changes", func(t *testing.T) {
		t.Setenv("PATH", filepath.Dir(bin)+string(os.PathListSeparator)+os.Getenv("PATH"))
		project := gitProject(t)
		project.run(2, "hooks", "install")
		absent(t, hook)
		write(t, "spaces.json", `{"version":1,"name":"project","root":"root","types":{"root":{"kind":"folder","accepts":[]}}}`)
		project.run(0, "init", "notes")
		project.json(0, "hooks", "install")
		info, err := os.Stat(hook)
		must(t, err)
		if info.Mode().Perm()&0100 == 0 {
			t.Fatal("hook is not executable")
		}
		project.run(0, "hooks", "install", ".")
		execute(t, 0, "git", "add", "spaces.json", "notes")
		execute(t, 0, "git", "commit", "-qm", "valid")
		before := execute(t, 0, "git", "rev-parse", "HEAD").out
		write(t, "notes/unexpected.txt", "unstaged")
		blocked := execute(t, 1, "git", "commit", "-qm", "invalid", "--allow-empty")
		contains(t, blocked.out+blocked.err, "unexpected.txt")
		if execute(t, 0, "git", "rev-parse", "HEAD").out != before {
			t.Fatal("Git accepted a commit despite nested drift")
		}
		project.run(2, "hooks", "install", "notes")
		write(t, "spaces.json", "invalid")
		project.run(2, "hooks", "install")
		must(t, os.Remove("spaces.json"))
		project.run(0, "hooks", "uninstall")
		absent(t, hook)
		project.run(0, "hooks", "uninstall")
		execute(t, 0, "git", "commit", "-qm", "unchecked", "--allow-empty")
		write(t, project.base+"/spaces.json", study)
		project.run(2, "hooks", "install", project.base)
	})
}
