package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unicode/utf8"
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

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Old checkout keys and tree fingerprints hash Python's ASCII JSON, including its spaces.
func quoted(text string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range text {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r >= 32 && r < 127 {
				b.WriteRune(r)
			} else {
				for _, u := range utf16.Encode([]rune{r}) {
					fmt.Fprintf(&b, "\\u%04x", u)
				}
			}
		}
	}
	b.WriteByte('"')
	return b.String()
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
	identity := fmt.Sprintf("[%s, %d, %d, null]", quoted(root), stat.Dev, stat.Ino)
	path := filepath.Join(base, "spaces", digest([]byte(identity))+".json")
	s.path = path
	// A remount can change the device number. This hint can veto access but never grant ownership.
	stable := fmt.Sprintf("[%s, %d]", quoted(root), stat.Ino)
	s.identityHint = filepath.Join(base, "spaces", "identities", digest([]byte(stable)))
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
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0666)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	return errors.Join(err, file.Close())
}

func replace(path string, data []byte, mode os.FileMode) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".spaces-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(tmp.Name()))
		}
	}()
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Chmod(mode)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
