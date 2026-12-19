package github

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/itzcull/spaces/internal/app"
)

var commit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func registryClient() *http.Client {
	return &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func OpenRegistry(repository, ref string) (app.RegistrySource, error) {
	client := registryClient()
	if strings.HasPrefix(ref, "v") {
		data, err := get(client, "https://api.github.com/repos/"+repository+"/commits/"+ref, "application/vnd.github.sha")
		if err != nil {
			return app.RegistrySource{}, err
		}
		ref = strings.TrimSpace(string(data))
	}
	if !commit.MatchString(ref) {
		return app.RegistrySource{}, fmt.Errorf("expected a full GitHub commit SHA")
	}
	base := "https://raw.githubusercontent.com/" + repository + "/" + ref + "/"
	return app.RegistrySource{BaseURL: base, Read: func(path string) ([]byte, error) {
		return get(client, base+path, "application/json")
	}}, nil
}

func get(client *http.Client, url, accept string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("registry: %s: %s", url, resp.Status)
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("registry: %s exceeds 1 MiB", url)
	}
	return data, nil
}
