package github

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegistryDownloadsAreBoundedAndNeverFollowRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/file", http.StatusFound)
		case "/file":
			w.Write([]byte("{}\n"))
		case "/large":
			w.Write([]byte(strings.Repeat(" ", (1<<20)+1)))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := registryClient()
	data, err := get(client, server.URL+"/file", "application/json")
	if err != nil || string(data) != "{}\n" {
		t.Fatalf("expected exact bytes: %q, %v", data, err)
	}
	for _, path := range []string{"/redirect", "/large", "/missing"} {
		if _, err := get(client, server.URL+path, "application/json"); err == nil {
			t.Errorf("accepted %s", path)
		}
	}
}
