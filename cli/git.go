package main

import (
	"net/url"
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

func remoteName(source string) string { return strings.TrimSuffix(filepath.Base(source), ".git") }
