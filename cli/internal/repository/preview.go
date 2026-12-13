package repository

type Observation struct {
	Status       string
	ConflictPath string
	Tracked      bool
	Untracked    bool
}

type Finding struct {
	Observation
	Action         string
	MayFastForward bool
	Drift          bool
}

func Preview(observed Observation) Finding {
	finding := Finding{Observation: observed}
	switch observed.Status {
	case "missing":
		finding.Action = "clone"
		finding.Drift = true
	case "behind":
		finding.Drift = true
		if observed.ConflictPath != "" {
			finding.Status = "blocked"
		} else {
			finding.Action = "fast-forward"
		}
	case "unknown", "clean":
		finding.Action = "fetch"
		finding.MayFastForward = true
	case "occupied", "unsafe", "wrong-remote", "inaccessible":
		finding.Drift = true
	}
	return finding
}
