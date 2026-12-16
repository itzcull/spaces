package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

type entry struct {
	Moves      []move   `json:"moves"`
	Before     []string `json:"before,omitempty"`
	Incomplete bool     `json:"incomplete"`
}

func containsPath(parent, child string) bool {
	return parent == child || strings.HasPrefix(child, parent+"/")
}

func moveDestination(pending [][]move, path string) bool {
	for _, steps := range pending {
		for _, step := range steps {
			if containsPath(step.To, path) {
				return true
			}
		}
	}
	return false
}

func (m move) applied(store LayoutStore, root string) (bool, error) {
	source, err := store.Checked(root, m.From)
	if err != nil {
		return false, err
	}
	target, err := store.Checked(root, m.To)
	if err != nil {
		return false, err
	}
	if (source == nil) == (target == nil) {
		return false, fmt.Errorf("expected exactly one of %s and %s", m.From, m.To)
	}
	return target != nil, nil
}

func (s *state) verifyHistory(m manifest) error {
	for i, h := range s.History {
		if i >= len(m.Migrations) || !slices.Equal(m.Migrations[i], h.Moves) {
			return fail(MigrationHistory, "applied migrations changed; restore the original declaration")
		}
	}
	return nil
}

func (s *state) pendingVersions(store LayoutStore, root string, m manifest) ([][]move, error) {
	if err := s.verifyHistory(m); err != nil {
		return nil, err
	}
	if len(s.History) > 0 && s.History[len(s.History)-1].Incomplete {
		return nil, fail(MigrationHistory, "interrupted migration; run rollback")
	}
	if len(m.Versions) == 0 {
		return nil, nil
	}
	return s.pendingTransitions(store, root, m, m.Fresh)
}

func (s *state) migrate(store LayoutStore, root string, pending [][]move) ([]string, error) {
	var completed []string
	if len(pending) == 0 {
		return completed, s.save()
	}
	for _, moves := range pending {
		record := entry{Moves: moves, Incomplete: true}
		for _, move := range moves {
			if _, err := store.Checked(root, move.From); err != nil {
				return completed, err
			}
			hash, err := store.Fingerprint(filepath.Join(root, move.From))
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
			if err := store.Move(root, move.From, move.To); err != nil {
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

func (h entry) reverseMoves(store LayoutStore, root string) ([]move, error) {
	if len(h.Before) != len(h.Moves) {
		return nil, errors.New("invalid migration record")
	}
	var reverse []move
	for i, step := range h.Moves {
		moved, err := step.applied(store, root)
		if err != nil {
			return nil, err
		}
		path := step.To
		if !moved && h.Incomplete {
			path = step.From
		}
		hash, err := store.Fingerprint(filepath.Join(root, path))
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

type RollbackResult struct {
	Version  int      `json:"version"`
	Restored []string `json:"restored"`
}

func (s *state) rollback(store LayoutStore, root string, m manifest) (RollbackResult, error) {
	var result RollbackResult
	if len(s.History) > 0 && !s.History[len(s.History)-1].Incomplete {
		// A newer version may have arrived through Git.
		if _, err := s.pendingVersions(store, root, m); err != nil {
			return result, err
		}
	} else if err := s.verifyHistory(m); err != nil {
		return result, err
	}
	last := len(s.History) - 1
	if last >= 0 && s.History[last].Incomplete && len(m.Migrations) > len(s.History) {
		return result, fail(RollbackBlocked, "interrupted version has newer declarations; restore the reviewed history at interruption before rollback")
	}
	if last < 0 || len(s.History[last].Before) == 0 {
		return result, fail(RollbackBlocked, "no local migration to undo")
	}
	reverse, err := s.History[last].reverseMoves(store, root)
	if err != nil {
		return result, fail(RollbackBlocked, "%w", err)
	}
	s.History[last].Incomplete = true
	if err := s.save(); err != nil {
		return result, err
	}
	result.Version = last + 1
	result.Restored = []string{}
	for _, move := range reverse {
		if err := store.Move(root, move.From, move.To); err != nil {
			return result, err
		}
		result.Restored = append(result.Restored, move.To)
	}
	s.History = s.History[:last]
	return result, s.save()
}
