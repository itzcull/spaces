package resource_test

import (
	"github.com/itzcull/spaces/internal/resource"
	"testing"
)

func TestFileOwnership(t *testing.T) {
	saved := resource.Digest([]byte("original"))
	for _, tc := range []struct{ current, saved, want string }{
		{"desired", "", ""},
		{"original", saved, "update"},
		{"original", "", "conflict"},
		{"edited", saved, "conflict"},
		{"", saved, "conflict"},
	} {
		if got := resource.FileAction("desired", []byte(tc.current), tc.saved); got != tc.want {
			t.Errorf("current %q with digest %q: got %q, want %q", tc.current, tc.saved, got, tc.want)
		}
	}
}
