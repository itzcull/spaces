package tests_test

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func testRejectedOpen(t *testing.T, bin string) {
	s := start(t)
	t.Setenv("HOME", filepath.Join(s.base, "home"))
	t.Setenv("SPACES_HOME", filepath.Join(s.base, "spaces"))
	t.Setenv("HOST_TOKEN", "fixture-only")
	const path = "spaces/study/spaces.json"
	write(t, path, study)
	reject := func(reason string, args ...string) {
		t.Helper()
		result := execute(t, 2, bin, append([]string{"open"}, args...)...)
		contains(t, result.err, reason)
		if result.out != "" || strings.Contains(result.err, "fixture-only") || strings.Contains(result.err, "bash:") {
			t.Fatal("rejected open produced shell output or exposed a credential")
		}
	}
	reject("not trusted", "study")
	absent(t, "state")
	execute(t, 0, bin, "trust", "study")
	reject("--config", "--config", path)
	reject("extra arguments", "study", "other")
	decodeReceipt(t, execute(t, 2, bin, "open", "study", "--json"), 2)
	write(t, path, study+"\n")
	reject("not trusted", "study")
	write(t, path, "invalid")
	reject("spaces.json", "study")
	write(t, path, study)
	execute(t, 0, bin, "untrust", "study")
	reject("not trusted", "study")
	absent(t, "spaces/study/Notes", "spaces/study/.spaces", "home/.bash_history")
}

func testOpen(t *testing.T, bin string) {
	s := start(t)
	home := filepath.Join(s.base, "home")
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("PATH", filepath.Dir(bin)+":/usr/bin:/bin")
	t.Setenv("SPACES_HOME", filepath.Join(s.base, "spaces"))
	t.Setenv("SPACE_NAME", "parent")
	t.Setenv("HOST_TOKEN", "fixture-only")
	t.Setenv("SHELL", "/missing")
	t.Setenv("BASH_ENV", filepath.Join(home, ".bashrc"))
	t.Setenv("PROMPT_COMMAND", "touch unexpected")
	write(t, "home/.bashrc", "touch unexpected")
	write(t, "home/.bash_profile", "touch unexpected")

	const input = `{"version":1,"name":"atlas","root":"tree",
		"types":{"tree":{"kind":"folder","requires":{"Notes":"notes"}},"notes":{"kind":"folder"}},
		"environment":{"PROFILE":"${SPACE_ROOT}/${SPACE_NAME}","TEXT":"$(touch unexpected)"}}`
	write(t, "spaces/atlas/spaces.json", input)
	write(t, "field site/spaces.json", strings.Replace(input, "atlas", "relay", 1))
	execute(t, 0, bin, "trust", "atlas")
	execute(t, 0, bin, "trust", "./field site")

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	open := func(name, dir string, args ...string) func() {
		t.Helper()
		cmd := exec.CommandContext(ctx, bin, append([]string{"open"}, args...)...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		stdin, err := cmd.StdinPipe()
		must(t, err)
		context.AfterFunc(ctx, func() { _ = stdin.Close() })
		stdout, err := cmd.StdoutPipe()
		must(t, err)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		must(t, cmd.Start())
		const verify = `[[ $- == *i* && -n $BASH_VERSION && -z ${HOST_TOKEN+x} && ` +
			`-z ${BASH_ENV+x} && $TEXT == '$(touch unexpected)' ]] && ` +
			`echo "$SPACE_NAME:$SPACE_ROOT:$PWD:$PROFILE:$HOME" || echo failed`
		_, err = fmt.Fprintln(stdin, verify)
		must(t, err)
		lines := bufio.NewScanner(stdout)
		root := filepath.Join(s.base, dir)
		if !lines.Scan() || lines.Text() != name+":"+root+":"+root+":"+root+"/"+name+":"+home {
			t.Fatalf("wrong interactive environment for %s", name)
		}
		return func() {
			t.Helper()
			_, err := fmt.Fprintln(stdin, `spaces doctor --env && cd "$HOME"; echo "$SPACE_NAME:$SPACE_ROOT"; exit 7`)
			must(t, err)
			must(t, stdin.Close())
			if !lines.Scan() || lines.Text() != "matching" {
				t.Fatalf("wrong active identity in %s", name)
			}
			if !lines.Scan() || lines.Text() != name+":"+root {
				t.Fatal("changing directories changed activation")
			}
			if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 7 {
				t.Fatalf("expected shell status 7, got %v", err)
			}
			if strings.Contains(stderr.String(), "fixture-only") {
				t.Fatal("parent credential appeared in output")
			}
			absent(t, root+"/.spaces", root+"/Notes", root+"/unexpected")
		}
	}
	exitAtlas := open("atlas", "spaces/atlas", "atlas")
	exitRelay := open("relay", "field site", "./field site")
	exitRelay()
	exitAtlas()
	cwd, err := os.Getwd()
	must(t, err)
	if cwd != s.base || os.Getenv("SPACE_NAME") != "parent" {
		t.Fatal("open changed the caller")
	}
	absent(t, "home/.bash_history", "home/unexpected")
	must(t, os.Mkdir("field site/src", 0755))
	t.Chdir("field site/src")
	open("relay", "field site")()
}
