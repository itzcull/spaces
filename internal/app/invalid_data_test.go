package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
)

func TestInvalidNamePatternsCannotSelectOrCreateContent(t *testing.T) {
	note := contentType{NamingRule: json.RawMessage(`"unfinished`)}
	if _, err := note.resolveNamingRule(nil); err == nil {
		t.Fatal("accepted a truncated naming rule")
	}
	if _, err := nextNumber(nil, fileTemplate{Filename: "{number}-\xff"}, "md"); err == nil {
		t.Fatal("allocated a number for an invalid UTF-8 filename")
	}
}

func TestDamagedDeclarationCannotSupplyAPropertyOrReceiveAnImport(t *testing.T) {
	m := manifest{declaration: []byte(`{"name":"study",`)}
	var o execution
	o.Registry = func(string) ([]byte, error) {
		t.Fatal("requested a bundle despite invalid local input")
		return nil, nil
	}
	if err := o.addType("study", m); err == nil {
		t.Fatalf("expected invalid local input: %v", err)
	}
	if _, _, err := m.property([]string{"name"}); err == nil {
		t.Fatal("read a property from a truncated declaration")
	}
}

func TestInvalidBaselineCannotReplaceJournal(t *testing.T) {
	broken := json.RawMessage(`{"types":`)
	s := state{Synced: broken, journal: Journal{Save: func([]byte, bool) error {
		t.Fatal("saved invalid history")
		return nil
	}}}
	var invalid *json.MarshalerError
	if err := s.save(); !errors.As(err, &invalid) {
		t.Fatalf("expected serialization failure: %v", err)
	}
}

func TestInvalidEmbeddedJSONCannotProduceAPartialSnapshot(t *testing.T) {
	defer func() {
		if _, ok := recover().(*json.MarshalerError); !ok {
			t.Fatal("expected invalid embedded JSON to stop serialization")
		}
	}()
	pretty(config{Types: map[string]*contentType{"note": {Requires: json.RawMessage(`{`)}}})
}

type noSnapshot struct{ Files }

func (noSnapshot) Checked(string, string) (fs.FileInfo, error) { return nil, nil }

func TestDiffReportsWhichConfigurationCannotBeEncoded(t *testing.T) {
	broken := &config{Types: map[string]*contentType{"note": {Requires: json.RawMessage(`{`)}}}
	if diff, err := changesBetween(broken, &config{}); err == nil || !strings.Contains(err.Error(), "previous") || len(diff) != 0 {
		t.Fatalf("expected invalid previous configuration: %v %v", diff, err)
	}
	o := execution{Service: Service{Files: noSnapshot{}}}
	s := state{Synced: json.RawMessage(`{"version":1,"name":"work","root":"home","types":{"home":{"kind":"folder"}}}`)}
	if moves, err := o.compare("work", manifest{Config: broken}, &s); err == nil || !strings.Contains(err.Error(), "current") || moves {
		t.Fatalf("expected invalid current configuration: %v", err)
	}
}
