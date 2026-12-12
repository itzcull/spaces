package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var sshRemote = regexp.MustCompile("^git@[a-zA-Z0-9.-]+:[a-zA-Z0-9._/-]+$")

func remoteOK(source string) bool {
	if strings.ContainsAny(source, "\r\n\t ?#") {
		return false
	}
	if sshRemote.MatchString(source) {
		return true
	}
	u, err := url.Parse(source)
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	if u.Scheme == "file" {
		return u.User == nil && u.Host == "" && filepath.IsAbs(u.Path)
	}
	if u.Hostname() == "" || u.Path == "" || u.Path == "/" {
		return false
	}
	return (u.Scheme == "https" && u.User == nil) || (u.Scheme == "ssh" && (u.User == nil || u.User.String() == "git"))
}
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Dir = dir
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=file:https:ssh")
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %w", args[0], err)
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}
func remoteName(source string) string { return strings.TrimSuffix(filepath.Base(source), ".git") }
