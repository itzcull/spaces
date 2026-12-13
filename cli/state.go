package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/itzcull/spaces/internal/app"
	"github.com/itzcull/spaces/internal/workspace"
)

type state struct {
	PendingLink *decisionLink `json:"pendingLink,omitempty"`
	journal     app.Journal
	BirthTime   string            `json:"birthTime,omitempty"`
	Pins        map[string]string `json:"pins,omitempty"`
	Files       map[string]string `json:"files,omitempty"`
	History     []entry           `json:"history"`
}

func (svc Service) loadState(root string) (*state, error) {
	s, err := svc.loadJournal(root)
	if err == nil && s.PendingLink != nil {
		return nil, s.PendingLink.interrupted()
	}
	return s, err
}

func (svc Service) loadJournal(root string) (*state, error) {
	journal, err := svc.Journals.Open(root)
	if err != nil {
		return nil, err
	}
	s := &state{History: []entry{}, journal: journal, BirthTime: journal.BirthTime}
	if journal.Data != nil {
		if err = json.Unmarshal(journal.Data, &s); err != nil || s == nil {
			return nil, fmt.Errorf("invalid state: %s", journal.Path)
		}
	}
	if s.BirthTime != "" && s.BirthTime != journal.BirthTime {
		return nil, fmt.Errorf("checkout identity changed for %s; inspect the original journal before continuing", root)
	}
	s.BirthTime = journal.BirthTime
	return s, nil
}

func (s *state) save() error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return s.journal.Save(data, len(s.History) == 0 && s.Files == nil && s.PendingLink == nil)
}

func createFile(path string, data []byte) error {
	return workspace.Local{}.CreateFile(path, data)
}

func replace(path string, data []byte, mode os.FileMode) error {
	return workspace.Local{}.Replace(path, data, mode)
}
