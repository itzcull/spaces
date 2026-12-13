package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unicode/utf8"

	"github.com/itzcull/spaces/internal/resource"
	"github.com/itzcull/spaces/internal/workspace"
)

type state struct {
	PendingLink  *decisionLink `json:"pendingLink,omitempty"`
	identityHint string
	BirthTime    string            `json:"birthTime,omitempty"`
	Pins         map[string]string `json:"pins,omitempty"`
	path         string
	Files        map[string]string `json:"files,omitempty"`
	History      []entry           `json:"history"`
}

func loadState(root string) (*state, error) {
	s, err := loadJournal(root)
	if err == nil && s.PendingLink != nil {
		return nil, s.PendingLink.interrupted()
	}
	return s, err
}

func loadJournal(root string) (*state, error) {
	s := &state{History: []entry{}}
	info, err := os.Stat(root)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if !utf8.ValidString(root) {
		return nil, fmt.Errorf("invalid UTF-8 in root: %q", root)
	}
	base := os.Getenv("XDG_STATE_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		base = filepath.Join(home, ".local", "state")
	}
	stat := info.Sys().(*syscall.Stat_t)
	// Keep the previous journal key. Birth time can veto reused inodes, not grant ownership.
	born := checkoutBirth(root)
	s.BirthTime = born
	identity := fmt.Sprintf("[%s, %d, %d, null]", resource.Quoted(root), stat.Dev, stat.Ino)
	path := filepath.Join(base, "spaces", resource.Digest([]byte(identity))+".json")
	s.path = path
	// A remount can change the device number. This hint can veto access but never grant ownership.
	stable := fmt.Sprintf("[%s, %d]", resource.Quoted(root), stat.Ino)
	s.identityHint = filepath.Join(base, "spaces", "identities", resource.Digest([]byte(stable)))
	hint, err := os.ReadFile(s.identityHint)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if hint != nil && (string(hint) != filepath.Base(path) || os.IsNotExist(err)) {
		return nil, fmt.Errorf("checkout identity or journal changed for %s; restore the original mount and state before continuing", root)
	}
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(data, &s); err != nil || s == nil {
		return nil, fmt.Errorf("invalid state: %s", path)
	}
	if s.BirthTime != "" && s.BirthTime != born {
		return nil, fmt.Errorf("checkout identity changed for %s; inspect the original journal before continuing", root)
	}
	s.BirthTime = born
	return s, nil
}

func (s *state) save() error {
	if len(s.History) == 0 && s.Files == nil && s.PendingLink == nil {
		if _, err := os.Stat(s.path); os.IsNotExist(err) {
			return nil
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	previous, err := os.ReadFile(s.path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(s.identityHint), 0700); err != nil {
		return err
	}
	if !bytes.Equal(previous, data) {
		if err := replace(s.path, data, 0600); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(s.identityHint); os.IsNotExist(err) {
		return replace(s.identityHint, []byte(filepath.Base(s.path)), 0600)
	} else {
		return err
	}
}

func createFile(path string, data []byte) error {
	return workspace.Local{}.CreateFile(path, data)
}

func replace(path string, data []byte, mode os.FileMode) error {
	return workspace.Local{}.Replace(path, data, mode)
}
