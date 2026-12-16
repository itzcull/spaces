package app

import (
	"encoding/json"
	"fmt"
)

type state struct {
	journal Journal
	// Keep the original fields until Resolve can reject unsupported declarations.
	Synced    json.RawMessage `json:"synced,omitempty"`
	BirthTime string          `json:"birthTime,omitempty"`
	History   []entry         `json:"history"`
}

func (svc Service) loadState(root string) (*state, error) {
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
	return s.journal.Save(data, len(s.History) == 0 && s.Synced == nil)
}
