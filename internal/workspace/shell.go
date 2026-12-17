package workspace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/itzcull/spaces/internal/app"
)

func (Local) OpenShell(space app.Activation) (int, error) {
	env := space.ChildEnvironment(os.LookupEnv)
	if !filepath.IsAbs(env["HOME"]) {
		return 0, errors.New("open requires an absolute HOME")
	}
	// Bash can still read personal key bindings and history without startup scripts.
	env["INPUTRC"] = os.DevNull
	if _, declared := env["HISTFILE"]; !declared {
		env["HISTFILE"] = os.DevNull
	}
	return runChild(space.Path, env, exec.Command("/bin/bash", "--noprofile", "--norc", "-i"))
}

func (Local) RunProgram(space app.Activation, program string, args []string) (int, error) {
	env := space.ChildEnvironment(os.LookupEnv)
	if !filepath.IsAbs(env["HOME"]) {
		return 0, errors.New("exec requires an absolute HOME")
	}
	// Only the caller's arguments after -- select the program. The approved
	// declaration cannot set PATH or supply a command. Do not use a shell.
	cmd := exec.Command(program, args...) // nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	return runChild(space.Path, env, cmd)
}

func runChild(root string, env map[string]string, cmd *exec.Cmd) (int, error) {
	cmd.Dir = root
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return 128 + int(status.Signal()), nil
		}
		return exit.ExitCode(), nil
	}
	return 0, err
}
