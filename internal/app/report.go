package app

type Report struct {
	Root, Source, Phase string
	Changed, Drift      bool
	ChildExitCode       int
	Err                 error
	NotProcessed        []string
	Data                any
	Items               []any
}

type ResourceFinding struct {
	Path, Status string
}

type Adoption struct{ Resource, Path, Origin string }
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
type MissingProperty struct{ Property string }
type EnvironmentFinding struct {
	Key    string `json:"key"`
	Reason string `json:"reason"`
	Action string `json:"action"`
}
type Diagnostic struct{ Path, Severity, Reason, Action string }
type Warning struct{ Path, Status, Action string }
type ReviewReferences struct{}
type AmbiguousChange struct{}
