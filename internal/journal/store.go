package journal

import (
	"bytes"
	"fmt"
	"github.com/itzcull/spaces/internal/app"
	"os"
	"path/filepath"
	"syscall"
	"unicode/utf8"

	"github.com/itzcull/spaces/internal/resource"
	"github.com/itzcull/spaces/internal/workspace"
)

type Store struct{}

type record struct {
	path, identityHint string
}

func stateHome() (string, error) {
	if base := os.Getenv("XDG_STATE_HOME"); base != "" {
		return base, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "state"), nil
}

func (Store) Open(root string) (app.Journal, error) {
	s := record{}
	result := app.Journal{Save: s.save}
	info, err := os.Stat(root)
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return app.Journal{}, err
	}
	if !utf8.ValidString(root) {
		return app.Journal{}, fmt.Errorf("invalid UTF-8 in root: %q", root)
	}
	base, err := stateHome()
	if err != nil {
		return app.Journal{}, err
	}
	stat := info.Sys().(*syscall.Stat_t)
	// Keep the previous journal key. Birth time can veto reused inodes, not grant ownership.
	born := checkoutBirth(root)
	result.BirthTime = born
	identity := fmt.Sprintf("[%s, %d, %d, null]", resource.Quoted(root), stat.Dev, stat.Ino)
	path := filepath.Join(base, "spaces", resource.Digest([]byte(identity))+".json")
	s.path = path
	result.Path = path
	// A remount can change the device number. This hint can veto access but never grant ownership.
	stable := fmt.Sprintf("[%s, %d]", resource.Quoted(root), stat.Ino)
	s.identityHint = filepath.Join(base, "spaces", "identities", resource.Digest([]byte(stable)))
	result.Save = s.save
	hint, err := os.ReadFile(s.identityHint)
	if err != nil && !os.IsNotExist(err) {
		return app.Journal{}, err
	}
	data, err := os.ReadFile(path)
	if hint != nil && (string(hint) != filepath.Base(path) || os.IsNotExist(err)) {
		return app.Journal{}, fmt.Errorf("checkout identity or journal changed for %s; restore the original mount and state before continuing", root)
	}
	if os.IsNotExist(err) {
		return result, nil
	}
	if err != nil {
		return app.Journal{}, err
	}
	result.Data = data
	return result, nil
}

func (s record) save(data []byte, empty bool) error {
	if empty {
		if _, err := os.Stat(s.path); os.IsNotExist(err) {
			return nil
		}
	}
	previous, err := os.ReadFile(s.path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(s.identityHint), 0700); err != nil {
		return err
	}
	if !bytes.Equal(previous, data) {
		if err := (workspace.Local{}).Replace(s.path, data, 0600); err != nil {
			return err
		}
	}
	if _, err := os.Lstat(s.identityHint); os.IsNotExist(err) {
		return workspace.Local{}.Replace(s.identityHint, []byte(filepath.Base(s.path)), 0600)
	} else {
		return err
	}
}
