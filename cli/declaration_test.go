package main

import "testing"

func TestLegacyDeclarationUsesTheSuppliedTemplates(t *testing.T) {
	templates := Templates{Maintenance: "instructions", Policy: "policy"}
	m, err := templates.Resolve([]byte(`{"templates":["maintenance"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if m.Files[".agents/skills/space-maintenance/SKILL.md"] != "instructions" || m.Files["policies/space.md"] != "policy" {
		t.Fatalf("unexpected files: %v", m.Files)
	}
}

func TestDeclarationRejectsConflictingOwnersWithoutReadingTheCheckout(t *testing.T) {
	_, err := (Templates{}).Resolve([]byte(`{"version":1,"name":"study","layout":{"meetings":"repos/notes"}}`))
	if err == nil {
		t.Fatal("accepted a meetings directory inside the repository directory")
	}
}
