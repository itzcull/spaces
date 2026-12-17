package tests_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDoctorEnvironmentReportsKeysWithoutValues(t *testing.T) {
	s := start(t)
	t.Setenv("SPACES_HOME", s.base)
	t.Setenv("HOST_TOKEN", "host-private")
	const declaration = "study/spaces.json"
	input := strings.TrimSuffix(study, "}") + `,"environment":{"PROFILE":"${SPACE_ROOT}/declared-private","EMPTY":""}}`
	write(t, declaration, input)
	s.run(0, "trust", "study")
	for _, key := range []string{"SPACE_ROOT", "SPACE_NAME", "EMPTY", "PROFILE"} {
		t.Setenv(key, "")
		must(t, os.Unsetenv(key))
	}
	inactive := s.run(1, "doctor", "--env", "study").out
	contains(t, inactive, "inactive", "SPACE_ROOT", "SPACE_NAME", "missing", "spaces open")
	diagnose := func(code int) receipt {
		t.Helper()
		result := s.run(code, "doctor", "--env", "./study", "--json")
		for _, value := range []string{s.base, "declared-private", "active-private", "host-private", "HOST_TOKEN"} {
			if strings.Contains(result.out+result.err+inactive, value) {
				t.Fatal("diagnosis disclosed a setting")
			}
		}
		return decodeReceipt(t, result, code)
	}
	if got := diagnose(1); string(got.Data) != `"inactive"` {
		t.Fatal("expected an inactive environment")
	}
	t.Setenv("SPACE_NAME", "study")
	t.Setenv("PROFILE", "active-private")
	conflict := diagnose(1)
	if string(conflict.Data) != `"conflicting"` || len(conflict.Items) != 3 {
		t.Fatal("partial identity must conflict")
	}
	for i, key := range []string{"EMPTY", "PROFILE", "SPACE_ROOT"} {
		reason := "missing"
		if key == "PROFILE" {
			reason = "mismatched"
		}
		item := conflict.Items[i]
		if item["key"] != key || item["reason"] != reason || item["action"] == "" || item["action"] == nil {
			t.Fatalf("missing corrective action for %s", key)
		}
	}
	root := filepath.Join(s.base, "study")
	t.Setenv("SPACE_ROOT", root)
	t.Setenv("EMPTY", "")
	t.Setenv("PROFILE", root+"/declared-private")
	if got := diagnose(0); string(got.Data) != `"matching"` || len(got.Items) != 0 {
		t.Fatal("expected a match")
	}
	t.Setenv("SPACE_NAME", "relay")
	contains(t, s.run(1, "doctor", "--env", "study").out, "conflicting", "SPACE_NAME: mismatched")
	if read(t, declaration) != input || os.Getenv("SPACE_NAME") != "relay" {
		t.Fatal("diagnosis changed the space or caller")
	}
	write(t, declaration, input+"\n")
	contains(t, diagnose(2).Error, "not trusted")
	contains(t, s.run(2, "env", "study").err, "not trusted")
	absent(t, "study/.spaces", "study/Notes")
}

func TestDoctorEnvironmentRequiresApprovalBeforeComparison(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", study)
	contains(t, s.run(2, "doctor", "--env", "--config", "study/spaces.json").err, "--config")
	contains(t, s.run(2, "doctor", "--env", "./study").err, "not trusted")
	absent(t, "state")
}
