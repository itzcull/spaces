package workspace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"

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
	cmd := exec.Command("/bin/bash", "--noprofile", "--norc", "-i")
	cmd.Dir = space.Path
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	for key, value := range env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.Exited() {
		return exit.ExitCode(), nil
	}
	return 0, err
}
