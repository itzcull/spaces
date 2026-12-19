package app_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/itzcull/spaces/internal/app"
)

type reviewLayouts struct{ memoryLayouts }

func (l reviewLayouts) Checked(root, p string) (fs.FileInfo, error) { return l.space.Checked(root, p) }
func (l reviewLayouts) Fingerprint(p string) (string, error)        { return "original", nil }

func TestMigrationProposalDoesNotAdvanceTheBaselineOnFailure(t *testing.T) {
	const snapshot = "study/.spaces/snapshot.json"
	const migrations = "study/.spaces/migrations"
	const proposal = migrations + "/001-rename.json"
	for _, tc := range []struct {
		name, destination, reason string
		deny                      restrictedFiles
	}{
		{"case collision", "Guide", "overlapping move", restrictedFiles{}},
		{"excluded source", "notes", "excluded path", restrictedFiles{}},
		{"already moved", "notes", "already occupied", restrictedFiles{}},
		{"not a directory", "notes", "expected a directory", restrictedFiles{}},
		{"cannot prepare history", "notes", "permission", restrictedFiles{mkdir: migrations}},
		{"cannot save proposal", "notes", "permission", restrictedFiles{create: proposal}},
		{"cannot save baseline", "notes", "snapshot not updated", restrictedFiles{replace: snapshot}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := study()
			original := m.MapFS["study/spaces.json"]
			m.MapFS[snapshot] = original
			next := strings.Replace(string(original.Data), `"guide"`, `"`+tc.destination+`"`, 1)
			if tc.name == "excluded source" {
				next = strings.Replace(next, `"version":1`, `"version":1,"exclude":["guide"]`, 1)
			}
			m.MapFS["study/spaces.json"] = &fstest.MapFile{Data: []byte(next)}
			switch tc.name {
			case "already moved":
				m.MapFS["study/notes"] = &fstest.MapFile{Mode: fs.ModeDir}
			case "not a directory":
				m.MapFS["study/guide"] = &fstest.MapFile{}
			default:
				m.MapFS["study/guide"] = &fstest.MapFile{Mode: fs.ModeDir}
			}
			svc := m.service()
			svc.Layouts = reviewLayouts{memoryLayouts{space: m}}
			tc.deny.Files = m
			svc.Files = tc.deny
			result := svc.Run(app.Request{Command: "migration generate", Argument: "Rename", Moves: []string{"guide=" + tc.destination}, Target: app.Target{Path: "study"}})
			partial := tc.deny.replace != ""
			if result.Err == nil || !strings.Contains(result.Err.Error(), tc.reason) || result.Changed != partial || (m.MapFS[proposal] != nil) != partial || m.MapFS[snapshot] != original {
				t.Fatalf("expected %s with original baseline: %+v", tc.reason, result)
			}
		})
	}
}

func TestSyncRefusesAnUnreadableReviewedBaselineEvenWithLocalHistory(t *testing.T) {
	m := study()
	m.journal = []byte(`{"synced":` + emptySpace + `}`)
	m.MapFS["study/.spaces/snapshot.json"] = &fstest.MapFile{Data: []byte(emptySpace)}
	svc := m.service()
	svc.Files = restrictedFiles{Files: m, read: "study/.spaces/snapshot.json"}
	result := svc.Sync(app.Target{Path: "study"})
	if !errors.Is(result.Err, fs.ErrPermission) || result.Changed || m.MapFS["study/guide"] != nil {
		t.Fatalf("sync ignored the reviewed baseline: %+v", result)
	}
}
