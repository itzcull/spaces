package repository_test

import (
	"testing"

	"github.com/itzcull/spaces/internal/repository"
)

func TestOfflinePreview(t *testing.T) {
	for _, tc := range []struct {
		status, conflictPath      string
		wantStatus, wantAction    string
		wantDrift, mayFastForward bool
	}{
		{"missing", "", "missing", "clone", true, false},
		{"clean", "", "clean", "fetch", false, true},
		{"unknown", "", "unknown", "fetch", false, true},
		{"behind", "", "behind", "fast-forward", true, false},
		{"behind", "cache", "blocked", "", true, false},
		{"behind", "space.json", "blocked", "", true, false},
		{"dirty", "", "dirty", "", false, false},
		{"feature-branch", "", "feature-branch", "", false, false},
		{"detached", "", "detached", "", false, false},
		{"ahead", "", "ahead", "", false, false},
		{"diverged", "", "diverged", "", false, false},
		{"occupied", "", "occupied", "", true, false},
		{"unsafe", "", "unsafe", "", true, false},
		{"wrong-remote", "", "wrong-remote", "", true, false},
		{"inaccessible", "", "inaccessible", "", true, false},
	} {
		name := tc.status
		if tc.conflictPath != "" {
			name += "/" + tc.conflictPath
		}
		t.Run(name, func(t *testing.T) {
			got := repository.Preview(repository.Observation{Status: tc.status, ConflictPath: tc.conflictPath})
			want := repository.Finding{
				Observation:    repository.Observation{Status: tc.wantStatus, ConflictPath: tc.conflictPath},
				Action:         tc.wantAction,
				Drift:          tc.wantDrift,
				MayFastForward: tc.mayFastForward,
			}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
		})
	}
}
