package tests_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/itzcull/spaces/internal/resource"
	"github.com/itzcull/spaces/internal/workspace"
)

func TestCheckoutKeysKeepTheLegacyASCIIEncodingForSpecialNames(t *testing.T) {
	// Existing checkouts must still find journals created with ASCII JSON.
	const name = "team \"alpha\"\\\b\f\n\r\t~\x7fÀ🌊"
	const want = `"team \"alpha\"\\\b\f\n\r\t~\u007f\u00c0\ud83c\udf0a"`
	if got := resource.Quoted(name); got != want {
		t.Fatalf("encoded name: %s, want %s", got, want)
	}
}

func TestWorkspaceRefusesReservedOrEscapingMoveDestinations(t *testing.T) {
	s := start(t)
	write(t, "lab/notes/a", "preserve")
	write(t, "lab/file", "keep")
	for _, to := range []string{"../other", "./other", "other//notes", "/absolute", ".Git/notes", "spaces.json", "file/notes"} {
		if err := s.service.Layouts.Move(s.base+"/lab", "notes", to); err == nil {
			t.Fatalf("allowed destination %q", to)
		}
		if read(t, "lab/notes/a") != "preserve" {
			t.Fatalf("%q changed the source", to)
		}
	}
	absent(t, "other", "lab/other", "lab/.Git", "lab/spaces.json")
}

func TestWorkspaceLockRejectsMissingAndLinkedRoots(t *testing.T) {
	s := start(t)
	must(t, os.Symlink(s.base, "alias"))
	for _, root := range []string{"missing", "alias"} {
		unlock, err := s.service.Locks.Lock(root)
		if unlock != nil {
			must(t, unlock())
		}
		if err == nil {
			t.Fatalf("locked %q", root)
		}
	}
}

func TestJournalDefaultsToPrivateStateUnderTheHomeDirectory(t *testing.T) {
	s := start(t)
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", s.base)
	write(t, "study/spaces.json", study)
	s.run(0, "sync", "study")
	records, err := filepath.Glob(".local/state/spaces/*.json")
	must(t, err)
	if len(records) != 1 {
		t.Fatalf("journal files: %v", records)
	}
	info, err := os.Stat(records[0])
	must(t, err)
	if info.Mode().Perm() != 0600 {
		t.Fatalf("private journal mode: %v", info.Mode())
	}
	absent(t, "study/.spaces", "state")
}

func TestFailedReplacementPreservesDestinationAndLeavesNoTemporaryFile(t *testing.T) {
	root := t.TempDir()
	dest := filepath.Join(root, "snapshot")
	must(t, os.Mkdir(dest, 0755))
	local := workspace.Local{}
	if err := local.Replace(dest, []byte("new"), 0644); err == nil {
		t.Fatal("replaced directory")
	}
	folders(t, dest)
	entries, err := os.ReadDir(root)
	must(t, err)
	if len(entries) != 1 {
		t.Fatalf("left files: %v", entries)
	}
	if err := local.Replace(filepath.Join(root, "missing", "file"), nil, 0644); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing parent: %v", err)
	}
}
