package main

type Report struct {
	Root, Source, Phase string
	Changed, Drift      bool
	Err                 error
	NotProcessed        []string
	Data                any
	Items               []any
}

type ResourceFinding struct {
	Path, Status, Action string
	Current              []byte
	Proposed             string
}

type SkillFinding struct {
	Name, Source, Ref, Path, Status string
}

type Adoption struct{ Resource, Path, Origin string }
type RegisteredSpace struct{ Name, Path string }
type PlannedMove struct {
	Version              int
	From, To, Definition string
}
type MigrationStatus struct {
	Version      int
	Name, Status string
	Rollback     bool
	Reason       string
	Transition   any
}
type Reference struct {
	Referrer, Target string
	Line, Column     int
}
type Diagnostic struct{ Path, Severity, Reason, Action string }
type Warning struct{ Path, Status, Action string }
type ReviewReferences struct{}
type AmbiguousChange struct{}
