package tests_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrustAppliesOnlyToTheReviewedDeclarationAndCheckout(t *testing.T) {
	s := start(t)
	t.Setenv("SPACES_HOME", filepath.Join(s.base, "spaces"))
	const root = "spaces/study"
	write(t, root+"/spaces.json", study)
	check := func(trusted bool) {
		t.Helper()
		got, err := s.service.TrustedActivation("study")
		if trusted {
			must(t, err)
			if got.Path != filepath.Join(s.base, root) {
				t.Fatalf("wrong checkout: %s", got.Path)
			}
		} else if err == nil || got.Environment != nil {
			t.Fatal("unapproved activation returned settings")
		}
	}
	check(false)
	absent(t, "state")
	s.run(0, "trust", "study")
	check(true)
	write(t, root+"/spaces.json", study+"\n")
	check(false)
	s.json(0, "trust", "./spaces/study")
	check(true)
	must(t, os.Rename(root, "old"))
	write(t, root+"/spaces.json", study+"\n")
	check(false)
	t.Chdir(root)
	s.run(0, "trust")
	check(true)
	s.run(0, "untrust", "study")
	check(false)
	absent(t, ".spaces", "Notes")
}

func TestTrustResolvesLinksBeforeParentDirectories(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", study)
	write(t, "other/study/spaces.json", study)
	must(t, os.Mkdir("other/sub", 0755))
	must(t, os.Symlink("other/sub", "link"))
	s.run(0, "trust", "./link/../study")
	s.run(0, "env", "./other/study")
	s.run(2, "env", "./study")
	s.run(0, "untrust", s.base+"/link/../study")
	s.run(2, "env", "./other/study")
	s.run(2, "trust", "./missing/../study")
	must(t, os.Symlink("study", "alias"))
	s.run(2, "trust", "./alias/.")
}

func TestTrustUsesOneApprovalForAllSpellingsOfTheSameCheckout(t *testing.T) {
	s := start(t)
	write(t, "sites/study/spaces.json", study)
	if _, err := os.Stat("Sites/Study"); os.IsNotExist(err) {
		t.Skip("case-sensitive filesystem")
	}
	s.run(0, "trust", "./Sites/Study")
	s.run(0, "untrust", "./sites/study")
	s.run(2, "env", "./Sites/Study")
	s.run(0, "trust", "./sites/study")
	contains(t, s.run(0, "env", "./Sites/Study").out, filepath.Join(s.base, "sites/study"))
}

func TestTrustRejectsParentAndStartupOverridesWithoutPrintingValues(t *testing.T) {
	s := start(t)
	for _, key := range []string{
		"PATH", "TERM", "LANG", "LC_CTYPE", "SHELL", "BASH_ENV", "ENV", "SHELLOPTS", "INPUTRC",
		"PROMPT_COMMAND", "PS1", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "XDG_STATE_HOME",
	} {
		write(t, "study/spaces.json", strings.TrimSuffix(study, "}")+`,"environment":{"`+key+`":"hidden"}}`)
		got := s.json(2, "trust", "./study")
		contains(t, got.Error, key)
		if strings.Contains(got.Error, "hidden") {
			t.Fatal("trust error disclosed a setting")
		}
	}
	absent(t, "state")
}

func TestTrustedChildGetsOnlyItsSettingsAndAllowedParentVariables(t *testing.T) {
	s := start(t)
	for _, key := range []string{"HOST_TOKEN", "BASH_ENV", "PROMPT_COMMAND", "SSH_AUTH_SOCK", "LD_PRELOAD", "SPACE_NAME"} {
		t.Setenv(key, "parent-only")
	}
	t.Setenv("HOME", filepath.Join(s.base, "home"))
	t.Setenv("PATH", "/usr/bin:/bin")
	for _, name := range []string{"atlas", "relay"} {
		input := strings.Replace(study, "study", name, 1)
		write(t, name+"/spaces.json", strings.TrimSuffix(input, "}")+`,"environment":{"PROFILE":"${SPACE_NAME}"}}`)
		result := s.run(0, "trust", "./"+name)
		if strings.Contains(result.out+result.err, "parent-only") {
			t.Fatal("trust disclosed a parent setting")
		}
		a, err := s.service.TrustedActivation("./" + name)
		must(t, err)
		env := a.ChildEnvironment(os.LookupEnv)
		if env["HOME"] != os.Getenv("HOME") || env["PATH"] != os.Getenv("PATH") || env["PROFILE"] != name || env["SPACE_NAME"] != name {
			t.Fatal("child settings did not match the selected space")
		}
		for _, value := range env {
			if value == "parent-only" {
				t.Fatal("child inherited a private parent setting")
			}
		}
	}
}

func TestUntrustCanRevokeByPathEvenIfTheDeclarationIsBroken(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", study)
	s.run(0, "trust", "./study")
	write(t, "study/spaces.json", "invalid")
	s.run(0, "untrust", "./study")
	write(t, "study/spaces.json", study)
	if _, err := s.service.TrustedActivation("./study"); err == nil {
		t.Fatal("restoring a revoked declaration restored approval")
	}
}

func TestTrustRequiresPrivateStorageOutsideTheCheckout(t *testing.T) {
	s := start(t)
	write(t, "study/spaces.json", study)
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.base, "study", "private"))
	s.run(2, "trust", "./study")
	absent(t, "study/private")
	t.Setenv("XDG_STATE_HOME", filepath.Join(s.base, "state"))
	s.run(0, "trust", "./study")
	records, err := filepath.Glob("state/spaces/approvals/*")
	must(t, err)
	if len(records) != 1 {
		t.Fatalf("expected one private approval: %v", records)
	}
	path := records[0]
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != 0600 || strings.Contains(read(t, path), "study") {
		t.Fatal("approval must be private and contain no declaration text")
	}
	must(t, os.Chmod(path, 0644))
	if _, err := s.service.TrustedActivation("./study"); err == nil {
		t.Fatal("accepted a public approval")
	}
	must(t, os.Chmod(path, 0600))
	must(t, os.Rename(path, "saved"))
	must(t, os.Symlink(filepath.Join(s.base, "saved"), path))
	if _, err := s.service.TrustedActivation("./study"); err == nil {
		t.Fatal("accepted a linked approval")
	}
	s.run(2, "trust", "./study")
}

func TestTrustRefusesConflictingSelectors(t *testing.T) {
	s := start(t)
	write(t, "spaces.json", study)
	for _, command := range []string{"trust", "untrust"} {
		contains(t, s.run(2, command, "--config", "spaces.json").err, "--config")
		if strings.Contains(s.run(0, command, "--help").out, "--config") {
			t.Errorf("%s advertises --config", command)
		}
	}
	absent(t, "state")
}
