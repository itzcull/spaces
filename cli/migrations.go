package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/itzcull/spaces/internal/resource"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/itzcull/spaces/internal/workspace"
)

type entry struct {
	Moves      []move   `json:"moves"`
	Before     []string `json:"before,omitempty"`
	Incomplete bool     `json:"incomplete"`
}

func fingerprint(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(filepath.Base(path), "space.json") {
		return "", fmt.Errorf("refusing to move child space: %s", filepath.Dir(path))
	}
	if strings.EqualFold(filepath.Base(path), ".git") || !utf8.ValidString(path) {
		return "", fmt.Errorf("refusing Git content or invalid name: %q", path)
	}
	if info.Mode().IsRegular() {
		file, err := os.Open(path)
		if err != nil {
			return "", err
		}
		hash := sha256.New()
		_, err = io.Copy(hash, file)
		if err := errors.Join(err, file.Close()); err != nil {
			return "", err
		}
		return fmt.Sprintf("v2:file:%x", hash.Sum(nil)), nil
	}
	if !info.IsDir() {
		return "", fmt.Errorf("not a regular file or directory: %s", path)
	}
	children, err := os.ReadDir(path)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(children))
	for _, child := range children {
		hash, err := fingerprint(filepath.Join(path, child.Name()))
		if err != nil {
			return "", err
		}
		parts = append(parts, "["+resource.Quoted(child.Name())+", "+resource.Quoted(hash)+"]")
	}
	return "v2:directory:" + resource.Digest([]byte("["+strings.Join(parts, ", ")+"]")), nil
}

func containsPath(parent, child string) bool {
	return parent == child || strings.HasPrefix(child, parent+"/")
}

func (m manifest) validateMoves(resources map[string]bool) error {
	var paths []string
	for _, moves := range m.Migrations {
		if len(moves) == 0 {
			return errors.New("empty migration")
		}
		for _, move := range moves {
			for _, relative := range []string{move.From, move.To} {
				if !resource.SafePath(relative) {
					return fmt.Errorf("unsafe move: %s", relative)
				}
				key := resource.PathKey(relative)
				for _, other := range paths {
					if containsPath(other, key) || containsPath(key, other) {
						return fmt.Errorf("overlapping move at %s", relative)
					}
				}
				for path, file := range resources {
					if containsPath(key, path) || (file && containsPath(path, key)) {
						return fmt.Errorf("move overlaps managed resource: %s", path)
					}
				}
				paths = append(paths, key)
			}
		}
	}
	return nil
}

func moveDestination(pending [][]move, path string) bool {
	for _, steps := range pending {
		for _, step := range steps {
			if path == step.To {
				return true
			}
		}
	}
	return false
}

func (m move) applied(root string) (bool, error) {
	source, err := checked(root, m.From)
	if err != nil {
		return false, err
	}
	target, err := checked(root, m.To)
	if err != nil {
		return false, err
	}
	if (source == nil) == (target == nil) {
		return false, fmt.Errorf("expected exactly one of %s and %s", m.From, m.To)
	}
	return target != nil, nil
}

func (m move) apply(root string) error {
	if _, err := checked(root, m.From); err != nil {
		return err
	}
	if _, err := checked(root, m.To); err != nil {
		return err
	}
	target := filepath.Join(root, m.To)
	if err := os.MkdirAll(filepath.Dir(target), os.ModePerm); err != nil {
		return err
	}
	if err := workspace.MoveExclusive(filepath.Join(root, m.From), target); err != nil {
		return fmt.Errorf("move %s to %s: %w", m.From, m.To, err)
	}
	return nil
}

func (s *state) verifyHistory(m manifest) error {
	for i, h := range s.History {
		if i >= len(m.Migrations) || !slices.Equal(m.Migrations[i], h.Moves) {
			return fail(migrationHistory, "applied migrations changed; restore the original declaration")
		}
	}
	return nil
}

func (s *state) pendingVersions(root string, m manifest) ([][]move, error) {
	if err := s.verifyHistory(m); err != nil {
		return nil, err
	}
	if len(s.History) > 0 && s.History[len(s.History)-1].Incomplete {
		return nil, fail(migrationHistory, "interrupted migration; run rollback")
	}
	if len(m.Versions) > 0 {
		return s.pendingTransitions(root, m, m.Fresh)
	}
	pending := false
	for i, moves := range m.Migrations {
		completed := 0
		for _, move := range moves {
			moved, err := move.applied(root)
			if err != nil {
				return nil, err
			}
			if moved {
				completed++
				continue
			}
			if i < len(s.History) {
				return nil, fmt.Errorf("layout differs from applied v%d; review the restored paths", i+1)
			}
			if _, err := fingerprint(filepath.Join(root, move.From)); err != nil {
				return nil, err
			}
		}
		switch {
		case i < len(s.History):
			continue
		case completed == 0:
			pending = true
		case completed == len(moves) && !pending:
			s.History = append(s.History, entry{Moves: moves})
		default:
			return nil, fmt.Errorf("incomplete or out-of-order migration v%d", i+1)
		}
	}
	return m.Migrations[len(s.History):], nil
}

func (s *state) migrate(root string, pending [][]move) ([]string, error) {
	var completed []string
	if len(pending) == 0 {
		return completed, s.save()
	}
	for _, moves := range pending {
		record := entry{Moves: moves, Incomplete: true}
		for _, move := range moves {
			if _, err := checked(root, move.From); err != nil {
				return completed, err
			}
			hash, err := fingerprint(filepath.Join(root, move.From))
			if err != nil {
				return completed, err
			}
			record.Before = append(record.Before, hash)
		}
		s.History = append(s.History, record)
		if err := s.save(); err != nil {
			return completed, err
		}
		for _, move := range moves {
			if err := move.apply(root); err != nil {
				return completed, err
			}
			completed = append(completed, move.To)
		}
		s.History[len(s.History)-1].Incomplete = false
		if err := s.save(); err != nil {
			return completed, err
		}
	}
	return completed, nil
}

func (h entry) reverseMoves(root string) ([]move, error) {
	if len(h.Before) != len(h.Moves) {
		return nil, errors.New("invalid migration record")
	}
	var reverse []move
	for i, step := range h.Moves {
		moved, err := step.applied(root)
		if err != nil {
			return nil, err
		}
		path := step.To
		if !moved && h.Incomplete {
			path = step.From
		}
		hash, err := fingerprint(filepath.Join(root, path))
		if err != nil {
			return nil, err
		}
		if hash != h.Before[i] {
			return nil, fmt.Errorf("cannot restore %s: paths or contents changed", step.From)
		}
		if moved {
			reverse = append(reverse, move{From: step.To, To: step.From})
		}
	}

	slices.Reverse(reverse)
	return reverse, nil
}

type rollbackResult struct {
	Version  int      `json:"version"`
	Restored []string `json:"restored"`
}

func (s *state) rollback(root string, m manifest) (rollbackResult, error) {
	var result rollbackResult
	if len(s.History) > 0 && !s.History[len(s.History)-1].Incomplete {
		// A newer version may have arrived through Git.
		if _, err := s.pendingVersions(root, m); err != nil {
			return result, err
		}
	} else if err := s.verifyHistory(m); err != nil {
		return result, err
	}
	last := len(s.History) - 1
	if last >= 0 && s.History[last].Incomplete && len(m.Migrations) > len(s.History) {
		return result, fail(rollbackBlocked, "interrupted version has newer declarations; restore the reviewed history at interruption before rollback")
	}
	if last < 0 || len(s.History[last].Before) == 0 {
		return result, fail(rollbackBlocked, "no local migration to undo")
	}
	reverse, err := s.History[last].reverseMoves(root)
	if err != nil {
		return result, fail(rollbackBlocked, "%w", err)
	}
	s.History[last].Incomplete = true
	if err := s.save(); err != nil {
		return result, err
	}
	result.Version = last + 1
	result.Restored = []string{}
	for _, move := range reverse {
		if err := move.apply(root); err != nil {
			return result, err
		}
		result.Restored = append(result.Restored, move.To)
	}
	s.History = s.History[:last]
	return result, s.save()
}
